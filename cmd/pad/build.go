package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const toolkit = "github.com/tinywidget/tinywidget"

// app is a package that can be shown.
type app struct {
	Name    string // for the menu
	path    string // to import
	program bool   // it calls web.Run itself
	module  string // the folder of its go.mod
}

// goPackage is a part of what go list -json tells.
type goPackage struct {
	ImportPath, Name, Dir string
	GoFiles, EmbedFiles   []string
	Imports               []string
	Standard              bool
	Module                *struct {
		Dir, GoMod, Version string
		Replace             *struct{ Version string }
	}
	Error *struct{ Err string }
}

func goCommand(dir string, args ...string) *exec.Cmd {
	c := exec.Command("go", args...)
	c.Dir = dir
	c.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	return c
}

func list(dir string, args ...string) ([]goPackage, error) {
	c := goCommand(dir, append([]string{"list", "-e", "-json"}, args...)...)
	var problems bytes.Buffer
	c.Stderr = &problems
	out, err := c.Output()
	if err != nil {
		return nil, errors.New(strings.TrimSpace(problems.String()))
	}
	var all []goPackage
	for d := json.NewDecoder(bytes.NewReader(out)); ; {
		var p goPackage
		if err := d.Decode(&p); err == io.EOF {
			return all, nil
		} else if err != nil {
			return nil, err
		}
		all = append(all, p)
	}
}

// find returns the apps among the packages.
func find(dir string, patterns []string) ([]app, error) {
	all, err := list(dir, append([]string{"--"}, patterns...)...)
	if err != nil {
		return nil, err
	}
	var apps []app
	for _, p := range all {
		if p.Module == nil {
			if p.Error != nil {
				return nil, errors.New(p.Error.Err)
			}
			continue
		}
		program := p.Name == "main" && slices.Contains(p.Imports, toolkit+"/backend/web")
		if program || slices.Contains(p.Imports, toolkit) && hasNew(p) {
			apps = append(apps, app{Name: p.ImportPath, path: p.ImportPath, program: program, module: p.Module.Dir})
		}
	}
	shorten(apps)
	return apps, nil
}

// shorten leaves out what all names begin with.
func shorten(apps []app) {
	if len(apps) == 1 {
		apps[0].Name = apps[0].Name[strings.LastIndex(apps[0].Name, "/")+1:]
		return
	}
	for len(apps) > 1 {
		first, _, ok := strings.Cut(apps[0].Name, "/")
		if !ok || slices.ContainsFunc(apps, func(a app) bool { return !strings.HasPrefix(a.Name, first+"/") }) {
			return
		}
		for i := range apps {
			apps[i].Name = apps[i].Name[len(first)+1:]
		}
	}
}

// hasNew looks for a function New that can be called without arguments.
func hasNew(p goPackage) bool {
	for _, name := range p.GoFiles {
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(p.Dir, name), nil, parser.SkipObjectResolution)
		if f == nil || err != nil && len(f.Decls) == 0 {
			continue
		}
		for _, d := range f.Decls {
			d, ok := d.(*ast.FuncDecl)
			if !ok || d.Name.Name != "New" || d.Recv != nil || d.Type.TypeParams != nil {
				continue
			}
			in, out := d.Type.Params.List, d.Type.Results
			variadic := false
			if len(in) == 1 {
				_, variadic = in[0].Type.(*ast.Ellipsis)
			}
			return (len(in) == 0 || variadic) && out != nil && out.NumFields() == 1
		}
	}
	return false
}

// wrapper is the program around an app that has only New.
const wrapper = `package main

import (
	"log"

	"` + toolkit + `/backend/web"

	app %q
)

func main() { log.Fatal(web.Run(app.New())) }
`

// problem is what the compiler complains about.
type problem struct {
	File string `json:"file"` // as a person wants to read it, or ""
	Path string `json:"path"` // the whole name
	Line int    `json:"line"`
	Col  int    `json:"col"`
	Text string `json:"text"`
}

// build compiles an app to the file out. temp is a folder for more files.
func build(a app, temp, out string) ([]problem, error) {
	args := []string{"build", "-ldflags=-s -w", "-o", out}
	if a.program {
		args = append(args, a.path)
	} else {
		// The wrapper has to be in the app's module, but shouldn't turn up in the
		// app's folder. With -overlay it is only as if it were there.
		const folder = ".tinywidget-pad"
		source, overlay := filepath.Join(temp, "main.go"), filepath.Join(temp, "overlay.json")
		place := filepath.Join(a.module, folder, "main.go")
		text, _ := json.Marshal(map[string]any{"Replace": map[string]string{place: source}})
		if err := errors.Join(os.WriteFile(source, fmt.Appendf(nil, wrapper, a.path), 0o600),
			os.WriteFile(overlay, text, 0o600)); err != nil {
			return nil, err
		}
		args = append(args, "-overlay="+overlay, "./"+folder)
	}
	said, err := goCommand(a.module, args...).CombinedOutput()
	if err == nil {
		return nil, nil
	}
	if _, ok := err.(*exec.ExitError); !ok {
		return nil, err
	}
	return problems(a.module, string(said)), nil
}

var place = regexp.MustCompile(`^(.+?\.go):(\d+):(?:(\d+):)? (.*)$`)

// problems reads what go build has printed.
func problems(dir, said string) []problem {
	var all []problem
	for line := range strings.Lines(said) {
		line = strings.TrimRight(line, "\r\n")
		if m := place.FindStringSubmatch(line); m != nil {
			p := problem{File: m[1], Path: m[1], Text: m[4]}
			p.Line, _ = strconv.Atoi(m[2])
			p.Col, _ = strconv.Atoi(m[3])
			if !filepath.IsAbs(p.Path) {
				p.Path = filepath.Join(dir, p.Path)
			}
			all = append(all, p)
		} else if strings.HasPrefix(line, "\t") && len(all) > 0 {
			all[len(all)-1].Text += "\n" + strings.TrimSpace(line) // more about the same
		} else if line != "" && !strings.HasPrefix(line, "# ") {
			all = append(all, problem{Text: line})
		}
	}
	return all
}

// folders returns where the sources of an app are that a person may change: its
// own module and others on this computer, but not the downloaded ones.
func folders(a app) (dirs, files []string) {
	all, err := list(a.module, "-deps", "--", a.path)
	if err != nil {
		return nil, nil
	}
	for _, p := range all {
		m := p.Module
		if p.Standard || m == nil || m.Version != "" && (m.Replace == nil || m.Replace.Version != "") {
			continue
		}
		dirs = append(dirs, p.Dir)
		for _, f := range p.EmbedFiles {
			files = append(files, filepath.Join(p.Dir, f))
		}
		if !slices.Contains(files, m.GoMod) {
			files = append(files, m.GoMod)
		}
	}
	return dirs, files
}

// state is different after any of the sources has changed.
func state(dirs, files []string) string {
	var b strings.Builder
	add := func(name string, i os.FileInfo) {
		fmt.Fprintln(&b, name, i.Size(), i.ModTime().UnixNano())
	}
	for _, d := range dirs {
		entries, _ := os.ReadDir(d)
		for _, e := range entries {
			if n := e.Name(); strings.HasSuffix(n, ".go") && !strings.HasSuffix(n, "_test.go") && n[0] != '.' {
				if i, err := e.Info(); err == nil {
					add(filepath.Join(d, n), i)
				}
			}
		}
	}
	for _, f := range files {
		if i, err := os.Stat(f); err == nil {
			add(f, i)
		}
	}
	return b.String()
}
