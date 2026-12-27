// playground makes the website where people write apps in the browser:
//
//	go run ./playground -http localhost:8018
//
// The folder that it writes has all that is needed. Any web server can serve
// it, because Go's compiler runs in the browser.
//
// TinyGo's doesn't. With -http and TinyGo on this computer, the page can also
// have it build what someone writes, for the browser and for boards. With
// -firmware, the folder has the examples for all boards, so that a website
// without TinyGo can flash those.
package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/tinywidget/tinywidget/playground/prepare"
)

//go:embed site
var site embed.FS

const toolkit = "github.com/tinywidget/tinywidget"

// examples are packages of the toolkit, in the order of the menu.
var examples = []string{"counter", "form", "elements", "gallery"}

// toolkitPackages can be imported, and are downloaded together with all that
// they need.
var toolkitPackages = []string{
	toolkit, toolkit + "/paint", toolkit + "/paint/fonts", toolkit + "/paint/icons", toolkit + "/scroll", prepare.Web,
}

// standard can be imported too. Those that the toolkit doesn't need are
// downloaded when someone uses them. Files, the network and syscall/js are left
// out on purpose: they are of no use in the sandbox, or on a board.
var standard = strings.Fields(`
	bufio bytes cmp container/heap container/list container/ring context
	encoding/base64 encoding/binary encoding/csv encoding/hex encoding/json errors
	fmt hash/crc32 hash/fnv image image/color io iter log maps math math/big
	math/bits math/cmplx math/rand math/rand/v2 reflect regexp runtime slices sort
	strconv strings sync sync/atomic text/tabwriter text/template time unicode
	unicode/utf16 unicode/utf8 unique`)

func main() {
	log.SetFlags(0)
	out := flag.String("o", "playground/dist", "the folder to write; what a former run left there is replaced")
	address := flag.String("http", "", "also serve it, such as at localhost:8018")
	firmware := flag.Bool("firmware", false, "also build the examples for all boards, which takes TinyGo and some minutes")
	flag.Parse()
	t, err := build(*out, *firmware, *address != "")
	if err != nil {
		log.Fatal(err)
	}
	if *address != "" {
		mux := http.NewServeMux()
		mux.Handle("/", http.FileServer(http.Dir(*out)))
		if t != nil {
			mux.Handle(buildPath, newServer(t))
		} else {
			fmt.Println("Without TinyGo, it can't build for boards.", errNoTinyGo)
		}
		fmt.Printf("Open http://%s\n", *address)
		log.Fatal(http.ListenAndServe(*address, mux))
	}
}

// manifest tells the worker what there is to download.
type manifest struct {
	Go     string `json:"go"`
	Folder string `json:"folder"` // its name changes with what is in it
	// Sizes are of the downloads that every program needs, compressed.
	Sizes map[string]int `json:"sizes"`
	// Imports are the packages that a person may import.
	Imports  []string                 `json:"imports"`
	Packages map[string]packageOnline `json:"packages"`
}

type packageOnline struct {
	// Start and Size are its place in base. Without a Size, it is a file of its
	// own.
	Start int      `json:"start,omitempty"`
	Size  int      `json:"size,omitempty"`
	File  string   `json:"file,omitempty"`
	Needs []string `json:"needs"` // directly
}

type exampleOnline struct {
	Name  string         `json:"name"`
	Files []prepare.File `json:"files"`
}

// build writes the website. It returns TinyGo if that is wanted and there.
func build(out string, firmware, serve bool) (*tinygo, error) {
	root, err := run("", "go", "list", "-m", "-f", "{{.Dir}}", toolkit)
	if err != nil {
		return nil, err
	}
	dir := strings.TrimSpace(string(root))
	goRoot, err := run(dir, "go", "env", "GOROOT")
	if err != nil {
		return nil, err
	}
	var tiny *tinygo
	if firmware || serve {
		if tiny, err = findTinyGo(dir); err != nil && (firmware || err != errNoTinyGo) {
			return nil, err
		}
	}
	temp, err := os.MkdirTemp("", "tinywidget-playground")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(temp)

	// What goes to the folder with a changing name.
	var (
		mu    sync.Mutex
		tools = map[string][]byte{}
		shown = make([]exampleOnline, len(examples))
		apps  = make([][]byte, len(examples))
		known *words
		m     = manifest{Go: runtime.Version(), Sizes: map[string]int{}}
	)
	jobs := []func() error{func() error {
		files, w, err := m.addPackages(dir)
		mu.Lock()
		defer mu.Unlock()
		known = w
		for name, data := range files {
			tools[name] = data
		}
		return err
	}}
	for name, path := range map[string]string{"compile.bin": "cmd/compile", "link.bin": "cmd/link", "helper.bin": "./playground/helper"} {
		jobs = append(jobs, func() error {
			data, err := compile(dir, filepath.Join(temp, name), path)
			mu.Lock()
			defer mu.Unlock()
			tools[name] = data
			return err
		})
	}
	for i, name := range examples {
		jobs = append(jobs, func() (err error) {
			shown[i], apps[i], err = example(dir, temp, name)
			return
		})
	}
	var wait sync.WaitGroup
	problems := make([]error, len(jobs))
	for i, job := range jobs {
		wait.Go(func() { problems[i] = job() })
	}
	wait.Wait()
	if err := errors.Join(problems...); err != nil {
		return nil, err
	}
	exec, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(goRoot)), "lib", "wasm", "wasm_exec.js"))
	if err != nil {
		return nil, err
	}
	tools["wasm_exec.js"] = exec
	online := boardsOnline{Boards: boards}
	var programs map[string][]byte
	if tiny != nil {
		online.TinyGo = tiny.version
		if serve {
			online.Server = strings.TrimPrefix(buildPath, "/")
		}
		if firmware {
			if programs, err = tiny.firmware(shown); err != nil {
				return nil, err
			}
			online.Ready = examples
		}
	}

	all := sha256.New()
	names := make([]string, 0, len(tools))
	for name := range tools {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		fmt.Fprintln(all, name, len(tools[name]))
		all.Write(tools[name])
	}
	m.Folder = fmt.Sprintf("go-%x", all.Sum(nil)[:8])
	for _, name := range []string{"compile.bin", "link.bin", "helper.bin", "base.bin"} {
		m.Sizes[name] = len(tools[name])
	}

	// Write all of it.
	if err := clean(out); err != nil {
		return nil, err
	}
	write := func(name string, data []byte) {
		name = filepath.Join(out, filepath.FromSlash(name))
		err = errors.Join(err, os.MkdirAll(filepath.Dir(name), 0o755), os.WriteFile(name, data, 0o644))
	}
	write(mark, nil)
	for name, data := range tools {
		write(m.Folder+"/"+name, data)
	}
	for i, e := range shown {
		write("examples/"+e.Name+".bin", apps[i])
	}
	for name, data := range programs {
		write("firmware/"+name, data)
	}
	write("boards.json", online.text())
	text, _ := json.Marshal(m)
	write("manifest.json", text)
	text, _ = json.Marshal(shown)
	write("examples.json", text)
	text, _ = json.Marshal(known)
	write("words.json", text)
	licences, lerr := licenceTexts(dir, strings.TrimSpace(string(goRoot)))
	write("licences.txt", licences)
	return tiny, errors.Join(err, lerr, fs.WalkDir(site, "site", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := site.ReadFile(path)
		if path == "site/run.html" && tiny != nil {
			page, err := tiny.frame(data)
			if err != nil {
				return err
			}
			write("run-tinygo.html", page)
		}
		// The frame for the apps may load nothing, so it has this inside.
		data = bytes.Replace(data, []byte("/* wasm_exec.js */"), exec, 1)
		write(strings.TrimPrefix(path, "site/"), data)
		return err
	}))
}

// mark is a file in folders that this program made and so may empty.
const mark = ".tinywidget-playground"

func clean(out string) error {
	entries, err := os.ReadDir(out)
	if errors.Is(err, fs.ErrNotExist) || err == nil && len(entries) == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(out, mark)); err != nil {
		return fmt.Errorf("%s has something else in it; choose another folder with -o", out)
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(out, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

func run(dir, name string, args ...string) ([]byte, error) {
	c := exec.Command(name, args...)
	c.Dir = dir
	c.Env = os.Environ()
	if dir != "" {
		c.Env = append(c.Env, "GOOS=js", "GOARCH=wasm", "GOWASM=", "GOFLAGS=", "GOEXPERIMENT=")
	}
	var problems bytes.Buffer
	c.Stderr = &problems
	out, err := c.Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %w\n%s", strings.Join(c.Args, " "), err, problems.Bytes())
	}
	return out, nil
}

// compile builds a program for the browser and compresses it. The name of the
// file doesn't say so, because some servers would act on it.
func compile(dir, out, path string, more ...string) ([]byte, error) {
	args := append([]string{"build", "-trimpath", "-ldflags=-s -w", "-o", out}, more...)
	if _, err := run(dir, "go", append(args, path)...); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(out)
	return compressed(data), err
}

func compressed(data []byte) []byte {
	var b bytes.Buffer
	w, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
	w.Write(data)
	w.Close()
	return b.Bytes()
}

// addPackages describes the packages that can be imported, with all that they
// need. It returns the files with what the compiler made of them, and the words
// for the editor.
func (m *manifest) addPackages(dir string) (map[string][]byte, *words, error) {
	args := append([]string{"list", "-export", "-deps", "-trimpath", "-gcflags=all=-dwarf=false",
		"-json=ImportPath,Export,Dir,GoFiles,Imports,ImportMap", "--"}, toolkitPackages...)
	text, err := run(dir, "go", append(args, standard...)...)
	if err != nil {
		return nil, nil, err
	}
	var all []listed
	for d := json.NewDecoder(bytes.NewReader(text)); d.More(); {
		var p listed
		if err := d.Decode(&p); err != nil {
			return nil, nil, err
		}
		if p.ImportPath != "unsafe" {
			all = append(all, p)
		}
	}
	m.Imports = append(slices.Concat(toolkitPackages, standard), "unsafe")
	m.Packages = map[string]packageOnline{}
	for _, p := range all {
		var o packageOnline
		for _, i := range p.Imports {
			if real, ok := p.ImportMap[i]; ok {
				i = real
			}
			if i != "unsafe" && i != "C" {
				o.Needs = append(o.Needs, i)
			}
		}
		m.Packages[p.ImportPath] = o
	}
	inBase := map[string]bool{}
	var add func(path string)
	add = func(path string) {
		if !inBase[path] {
			inBase[path] = true
			for _, n := range m.Packages[path].Needs {
				add(n)
			}
		}
	}
	for _, p := range append([]string{"runtime"}, toolkitPackages...) {
		add(p)
	}
	files := map[string][]byte{}
	var base []byte
	for _, p := range all {
		data, err := os.ReadFile(p.Export)
		if err != nil {
			return nil, nil, err
		}
		o := m.Packages[p.ImportPath]
		if inBase[p.ImportPath] {
			o.Start, o.Size = len(base), len(data)
			base = append(base, data...)
		} else {
			o.File = strings.ReplaceAll(p.ImportPath, "/", "_") + ".bin"
			files[o.File] = compressed(data)
		}
		m.Packages[p.ImportPath] = o
	}
	files["base.bin"] = compressed(base)
	// The backend is only for the program around someone's code.
	w, err := makeWords(all, slices.DeleteFunc(slices.Clone(toolkitPackages), func(p string) bool { return p == prepare.Web }))
	return files, w, err
}

// example returns the source of an example, and the program made from it in the
// same way as in the browser.
func example(dir, temp, name string) (e exampleOnline, wasm []byte, err error) {
	e.Name = name
	folder := filepath.Join(dir, "examples", name)
	entries, err := os.ReadDir(folder)
	if err != nil {
		return e, nil, err
	}
	for _, f := range entries {
		if n := f.Name(); strings.HasSuffix(n, ".go") && !strings.HasSuffix(n, "_test.go") {
			text, err := os.ReadFile(filepath.Join(folder, n))
			if err != nil {
				return e, nil, err
			}
			e.Files = append(e.Files, prepare.File{Name: n, Text: string(text)})
		}
	}
	// The file named like the example first.
	slices.SortStableFunc(e.Files, func(a, b prepare.File) int {
		first := func(f prepare.File) int {
			if f.Name == name+".go" {
				return 0
			}
			return 1
		}
		return first(a) - first(b)
	})
	p := prepare.Make(e.Files)
	if len(p.Problems) > 0 {
		return e, nil, fmt.Errorf("example %s: %+v", name, p.Problems)
	}
	// With -overlay, the files are only as if they were in the module.
	place := ".playground-" + name
	replace := map[string]string{}
	for _, f := range p.Files {
		real := filepath.Join(temp, name+"-"+f.Name)
		if err := os.WriteFile(real, []byte(f.Text), 0o600); err != nil {
			return e, nil, err
		}
		replace[filepath.Join(dir, place, f.Name)] = real
	}
	text, _ := json.Marshal(map[string]any{"Replace": replace})
	overlay := filepath.Join(temp, name+".json")
	if err := os.WriteFile(overlay, text, 0o600); err != nil {
		return e, nil, err
	}
	wasm, err = compile(dir, filepath.Join(temp, name+".wasm"), "./"+place, "-overlay="+overlay)
	return e, wasm, err
}

// licenceTexts is what has to come with the programs that people download.
func licenceTexts(dir, goRoot string) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("TinyWidget and this playground: Copyright 2026 John Harris, Apache License 2.0.\n" +
		"They contain work of others, and the website has Go's compiler and linker.\n")
	var problems error
	for _, part := range []struct{ what, file string }{
		{"Go, its compiler, its linker and its packages (BSD 3-clause)", filepath.Join(goRoot, "LICENSE")},
		{"The Go fonts, from Bigelow & Holmes (BSD 3-clause)", filepath.Join(dir, "licenses", "go-fonts.txt")},
		{"The editor: CodeMirror and Lezer (MIT)", filepath.Join(dir, "licenses", "codemirror.txt")},
		{"The flash tool: pako and atob-lite (MIT)", filepath.Join(dir, "licenses", "esptool.txt")},
		{"TinyGo, which is in programs for boards (BSD 3-clause)", filepath.Join(dir, "licenses", "tinygo.txt")},
		{"TinyWidget, Google's Material Icons, and Espressif's esptool-js (Apache License 2.0)", filepath.Join(dir, "LICENSE")},
	} {
		text, err := os.ReadFile(part.file)
		problems = errors.Join(problems, err)
		fmt.Fprintf(&b, "\n\n======== %s ========\n\n%s", part.what, text)
	}
	return b.Bytes(), problems
}
