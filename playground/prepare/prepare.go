// Package prepare makes a program out of what someone wrote in the playground.
package prepare

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"slices"
	"strconv"
)

// File is one of the source files, such as "counter.go".
type File struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// Problem is something that keeps the program from being built.
type Problem struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
	Text string `json:"text"`
}

// Import is an import and where it is.
type Import struct {
	Path string `json:"path"`
	File string `json:"file"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
}

// Program is what the compiler gets, if there are no problems.
type Program struct {
	Files    []File    `json:"files"`
	Imports  []Import  `json:"imports"`
	Problems []Problem `json:"problems"`
}

// Web is the package that shows an app in the browser.
const Web = "github.com/tinywidget/tinywidget/backend/web"

// MainFile is the name of the file that Make adds.
const MainFile = "playground_main.go"

// Wrapper is the program around a package with a function New.
type Wrapper struct {
	Main    string   // the text of a file with the function main
	Imports []string // what that file imports
	// OnlyNew is for wrappers that nothing works without, such as those that
	// start a board. A function main is a problem then.
	OnlyNew bool
}

// The names are long so that nothing in the app has the same.
var webWrapper = Wrapper{Imports: []string{Web}, Main: `package main

import playgroundWeb "` + Web + `"

func main() {
	if err := playgroundWeb.Run(New()); err != nil {
		panic(err)
	}
}
`}

// Make turns a package with a function New, like the examples, into a program.
// A package with a function main stays what it is. All lines stay where they
// are.
func Make(files []File) Program { return MakeFor(files, webWrapper) }

// MakeFor is Make with another program around the package.
func MakeFor(files []File, w Wrapper) (p Program) {
	set := token.NewFileSet()
	var hasMain, hasNew bool
	var name string
	at := func(pos token.Pos, text string) Problem {
		where := set.Position(pos)
		return Problem{where.Filename, where.Line, where.Column, text}
	}
	for _, f := range files {
		tree, err := parser.ParseFile(set, f.Name, f.Text, parser.SkipObjectResolution)
		if err != nil {
			var list scanner.ErrorList
			if !errors.As(err, &list) {
				p.Problems = append(p.Problems, Problem{File: f.Name, Line: 1, Col: 1, Text: err.Error()})
			}
			for _, e := range list {
				p.Problems = append(p.Problems, Problem{f.Name, e.Pos.Line, e.Pos.Column, e.Msg})
			}
			continue
		}
		if name == "" {
			name = tree.Name.Name
		} else if name != tree.Name.Name {
			p.Problems = append(p.Problems, at(tree.Name.Pos(), "this is package "+tree.Name.Name+", but the first file is package "+name))
		}
		for _, d := range tree.Decls {
			if d, ok := d.(*ast.FuncDecl); ok && d.Recv == nil {
				if d.Name.Name == "main" {
					hasMain = true
					if w.OnlyNew {
						p.Problems = append(p.Problems, at(d.Name.Pos(), "for a board, write a function New() tw.Widget instead of main"))
					}
				}
				if d.Name.Name == "New" {
					hasNew = true
					if in := d.Type.Params; in.NumFields() > 0 && !variadic(in) {
						p.Problems = append(p.Problems, at(d.Name.Pos(), "New must not need any arguments here"))
					}
				}
			}
		}
		for _, i := range tree.Imports {
			path, _ := strconv.Unquote(i.Path.Value)
			where := set.Position(i.Path.Pos())
			p.Imports = append(p.Imports, Import{path, f.Name, where.Line, where.Column})
		}
		start := set.Position(tree.Name.Pos()).Offset
		end := start + len(tree.Name.Name)
		p.Files = append(p.Files, File{f.Name, f.Text[:start] + "main" + f.Text[end:]})
	}
	if len(p.Problems) == 0 && !hasMain {
		if !hasNew {
			first := ""
			if len(files) > 0 {
				first = files[0].Name
			}
			p.Problems = append(p.Problems, Problem{first, 1, 1, "write a function New() tw.Widget that returns the app"})
		}
		p.Files = append(p.Files, File{MainFile, w.Main})
		for _, path := range w.Imports {
			p.Imports = append(p.Imports, Import{Path: path, File: MainFile, Line: 3, Col: 1})
		}
	}
	if len(p.Problems) > 0 {
		p.Files, p.Imports = nil, nil
	}
	slices.SortStableFunc(p.Problems, func(a, b Problem) int {
		if a.File != b.File {
			return 0
		}
		return a.Line - b.Line
	})
	return p
}

func variadic(in *ast.FieldList) bool {
	if len(in.List) != 1 {
		return false
	}
	_, ok := in.List[0].Type.(*ast.Ellipsis)
	return ok
}
