package main

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// words is what the editor knows about the toolkit: words.json.
//
// In its types and code, {path} stands for the name of an imported package,
// because each file can choose another one. In code, ${} and ${name} are the
// places to fill in.
type words struct {
	Packages map[string]*packageWords `json:"packages"`
	// Fits has what can be written where a type is wanted, by type.
	Fits map[string][]fit `json:"fits"`
}

type packageWords struct {
	Name    string `json:"name"`
	Members []word `json:"members"`
}

type word struct {
	Name string `json:"name"`
	Kind string `json:"kind,omitempty"` // struct, type, interface, function, constant or variable
	Type string `json:"type,omitempty"`
	Doc  string `json:"doc,omitempty"`
	// Code is what to write for a function.
	Code   string `json:"code,omitempty"`
	Fields []word `json:"fields,omitempty"`
	// Params are the names of its type parameters. Its fields use them.
	Params []string `json:"params,omitempty"`
}

type fit struct {
	Code string `json:"code"`
	// The member that explains it, if it is of a package.
	Path string `json:"path,omitempty"`
	Name string `json:"name,omitempty"`
}

// listed is a package as go list describes it.
type listed struct {
	ImportPath, Export, Dir string
	GoFiles, Imports        []string
	ImportMap               map[string]string
}

// makeWords reads the source of the packages at paths. All has them and what
// they need, each one after those that it needs.
func makeWords(all []listed, paths []string) (*words, error) {
	exports := map[string]string{}
	for _, p := range all {
		exports[p.ImportPath] = p.Export
	}
	fset := token.NewFileSet()
	known := fromSource{map[string]*types.Package{}, importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		return os.Open(exports[path])
	})}
	w := &words{Packages: map[string]*packageWords{}, Fits: map[string][]fit{}}
	var checked []*types.Package
	docs := map[token.Pos]string{} // by the place of the name
	for _, p := range all {
		if !slices.Contains(paths, p.ImportPath) {
			continue
		}
		var files []*ast.File
		for _, name := range p.GoFiles {
			f, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), nil, parser.ParseComments)
			if err != nil {
				return nil, err
			}
			files = append(files, f)
			findDocs(f, docs)
		}
		pkg, err := (&types.Config{Importer: known}).Check(p.ImportPath, fset, files, nil)
		if err != nil {
			return nil, err
		}
		known.packages[p.ImportPath] = pkg
		checked = append(checked, pkg)
	}
	if len(checked) != len(paths) {
		return nil, fmt.Errorf("words: found %d of %d packages", len(checked), len(paths))
	}

	wanted := map[string]types.Type{} // the types of all fields
	var want func(t types.Type)
	want = func(t types.Type) {
		if wanted[typeText(t)] == nil {
			wanted[typeText(t)] = t
			if s, ok := t.Underlying().(*types.Slice); ok {
				want(s.Elem())
			}
		}
	}
	for _, pkg := range checked {
		o := &packageWords{Name: pkg.Name()}
		w.Packages[pkg.Path()] = o
		for _, m := range members(pkg) {
			n := word{Name: m.Name(), Doc: docs[m.Pos()], Type: typeText(m.Type())}
			switch m := m.(type) {
			case *types.Const:
				n.Kind = "constant"
			case *types.Var:
				n.Kind = "variable"
			case *types.Func:
				n.Kind = "function"
				n.Code = call(m)
			case *types.TypeName:
				n.Kind, n.Type = "type", typeText(m.Type().Underlying())
				if g, ok := m.Type().(*types.Named); ok {
					for p := range g.TypeParams().TypeParams() {
						n.Params = append(n.Params, p.Obj().Name())
					}
				}
				switch u := m.Type().Underlying().(type) {
				case *types.Interface:
					n.Kind, n.Type = "interface", "interface"
				case *types.Struct:
					n.Kind, n.Type = "struct", "struct"
					for f := range u.Fields() {
						if shown(f) {
							n.Fields = append(n.Fields, word{Name: f.Name(), Type: typeText(f.Type()), Doc: docs[f.Pos()]})
							want(f.Type())
						}
					}
				}
			}
			o.Members = append(o.Members, n)
		}
	}
	for text, t := range wanted {
		if f := fits(t, checked); len(f) > 0 {
			w.Fits[text] = f
		}
	}
	return w, nil
}

type fromSource struct {
	packages map[string]*types.Package
	other    types.Importer
}

func (f fromSource) Import(path string) (*types.Package, error) {
	if p := f.packages[path]; p != nil {
		return p, nil
	}
	return f.other.Import(path)
}

// members are those that others can use, by name.
func members(pkg *types.Package) (all []types.Object) {
	for _, name := range pkg.Scope().Names() {
		if o := pkg.Scope().Lookup(name); o.Exported() {
			all = append(all, o)
		}
	}
	return all
}

func typeText(t types.Type) string {
	return types.TypeString(t, func(p *types.Package) string { return "{" + p.Path() + "}" })
}

var links = regexp.MustCompile(`\[(\*?[A-Za-z][\w.]*)\]`)

func findDocs(f *ast.File, docs map[token.Pos]string) {
	add := func(name *ast.Ident, groups ...*ast.CommentGroup) {
		for _, g := range groups {
			if text := strings.TrimSpace(g.Text()); text != "" {
				docs[name.Pos()] = links.ReplaceAllString(text, "$1")
				return
			}
		}
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			add(d.Name, d.Doc)
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					add(s.Name, s.Doc, d.Doc, s.Comment)
				case *ast.ValueSpec:
					for _, n := range s.Names {
						add(n, s.Doc, s.Comment, d.Doc)
					}
				}
			}
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if s, ok := n.(*ast.StructType); ok {
			for _, f := range s.Fields.List {
				for _, n := range f.Names {
					add(n, f.Doc, f.Comment)
				}
			}
		}
		return true
	})
}

// call is the code that calls a function of a package.
func call(f *types.Func) string {
	var args []string
	for p := range f.Signature().Params().Variables() {
		args = append(args, "${"+p.Name()+"}")
	}
	return f.Name() + "(" + strings.Join(args, ", ") + ")"
}

// fits lists code for a value of type t.
func fits(t types.Type, packages []*types.Package) (all []fit) {
	switch u := t.(type) {
	case *types.TypeParam:
		return nil // the editor looks up the type it stands for
	case *types.Basic:
		switch {
		case u.Info()&types.IsBoolean != 0:
			return []fit{{Code: "true"}, {Code: "false"}}
		case u.Info()&types.IsString != 0:
			return []fit{{Code: `"${}"`}}
		}
		return nil
	case *types.Slice, *types.Array:
		return []fit{{Code: typeText(t) + "{\n\t${}\n}"}}
	case *types.Signature:
		return []fit{{Code: function(u)}}
	}
	if typeText(t) == "{time}.Duration" {
		return []fit{{Code: "${200} * {time}.Millisecond"}}
	}
	target := t
	pointer, isPointer := t.(*types.Pointer)
	if isPointer {
		target = pointer.Elem()
	}
	wanted, isInterface := t.Underlying().(*types.Interface)
	for _, pkg := range packages {
		for _, m := range members(pkg) {
			add := func(code string) {
				all = append(all, fit{code, pkg.Path(), m.Name()})
			}
			name := "{" + pkg.Path() + "}." + m.Name()
			switch m := m.(type) {
			case *types.Const, *types.Var:
				if types.Identical(m.Type(), t) {
					add(name)
				} else if _, ok := m.(*types.Var); ok && isPointer && types.Identical(m.Type(), target) {
					add("&" + name)
				}
			case *types.Func:
				r := m.Signature().Results()
				if m.Signature().TypeParams() == nil && r.Len() == 1 && types.Identical(r.At(0).Type(), t) {
					add("{" + pkg.Path() + "}." + call(m))
				}
				// It can itself be the value, for a type such as Curve.
				if s, ok := t.Underlying().(*types.Signature); ok && types.Identical(m.Signature(), s) {
					add(name)
				}
			case *types.TypeName:
				s, ok := m.Type().Underlying().(*types.Struct)
				if !ok || !usable(s) {
					continue
				}
				made := m.Type()
				if g, ok := made.(*types.Named); ok && g.TypeParams() != nil {
					var err error
					if made, name, err = instance(g, name); err != nil {
						continue
					}
				}
				switch {
				case isInterface && !wanted.Empty() && types.Implements(types.NewPointer(made), wanted):
					add("&" + name + "{${}}")
				case !isInterface && types.Identical(made, target):
					if isPointer {
						name = "&" + name
					}
					add(name + "{${}}")
				}
			}
		}
	}
	return all
}

// instance fills in int for the types that a generic one needs, only to look at
// it, and adds places for them to the code.
func instance(g *types.Named, code string) (types.Type, string, error) {
	var args []types.Type
	var places []string
	for p := range g.TypeParams().TypeParams() {
		args = append(args, types.Typ[types.Int])
		places = append(places, "${"+p.Obj().Name()+"}")
	}
	t, err := types.Instantiate(nil, g, args, true)
	return t, code + "[" + strings.Join(places, ", ") + "]", err
}

// usable says if others can fill in such a struct.
func usable(s *types.Struct) bool {
	for f := range s.Fields() {
		if shown(f) {
			return true
		}
	}
	return s.NumFields() == 0
}

// shown says if others set such a field. They do with the Sizes in a Theme, but
// not with the Node in a widget.
func shown(f *types.Var) bool {
	if !f.Exported() || !f.Embedded() {
		return f.Exported()
	}
	s, ok := f.Type().Underlying().(*types.Struct)
	return ok && usable(s)
}

// function is an empty function, with names for what it is given.
func function(s *types.Signature) string {
	var params []string
	used := map[string]bool{}
	for p := range s.Params().Variables() {
		name := p.Name()
		if name == "" || name == "_" {
			text := typeText(p.Type())
			r, _ := utf8.DecodeRuneInString(text[strings.LastIndexAny(text, ".*]")+1:])
			name = string(unicode.ToLower(r))
		}
		for base, n := name, 2; used[name]; n++ {
			name = fmt.Sprint(base, n)
		}
		used[name] = true
		params = append(params, name+" "+typeText(p.Type()))
	}
	code := "func(" + strings.Join(params, ", ") + ")"
	switch s.Results().Len() {
	case 0:
		return code + " { ${} }"
	case 1:
		return code + " " + typeText(s.Results().At(0).Type()) + " {\n\treturn ${}\n}"
	}
	return code + " " + typeText(s.Results()) + " {\n\treturn ${}\n}"
}
