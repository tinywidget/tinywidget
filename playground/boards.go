package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/tinywidget/tinywidget/playground/prepare"
)

// board is one that the playground can make programs for.
type board struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	// Chip is what the flash tool calls it. The page writes to no other.
	Chip string `json:"chip,omitempty"`
	// Offset is where in the flash the program starts.
	Offset int `json:"offset"`
	// Format is bin for the flash tool, or uf2 for a file that a person copies
	// to the board.
	Format string `json:"format"`
	Screen string `json:"screen,omitempty"` // an entry of the page's menu
	Hint   string `json:"hint,omitempty"`

	pkg     string
	folder  string // in the repository, with the folder targets, or ""
	target  string
	args    []string
	noTouch bool
}

// boards are in the order of the menu. The Lyra Zero W isn't one of them: it
// needs a second repository, and its own way to get a program on it.
var boards = []board{
	{
		Name: "sunton-3248s035c", Title: "Sunton ESP32-3248S035C", Chip: "ESP32", Offset: 0x1000, Format: "bin", Screen: "320x480c",
		pkg: toolkit + "/backend/sunton/s3248s035c", folder: "backend/sunton", target: "targets/sunton-3248s035c.json",
	},
	{
		Name: "waveshare-s3lcd35b", Title: "Waveshare ESP32-S3-Touch-LCD-3.5B", Chip: "ESP32-S3", Offset: 0, Format: "bin", Screen: "320x480c",
		pkg: toolkit + "/backend/waveshare/s3lcd35b", folder: "backend/waveshare", target: "targets/waveshare-s3lcd35b.json",
	},
	{
		Name: "waveshare-p4lcd43", Title: "Waveshare ESP32-P4-WIFI6-Touch-LCD-4.3", Chip: "ESP32-P4", Offset: 0x2000, Format: "bin", Screen: "480x800",
		Hint: `Use the board's "USB TO UART" port.`,
		pkg:  toolkit + "/backend/waveshare/p4lcd43", folder: "backend/waveshare", target: "targets/waveshare-p4lcd43.json",
	},
	{
		Name: "jc4880p443", Title: "Guition JC4880P443C", Chip: "ESP32-P4", Offset: 0x2000, Format: "bin", Screen: "480x800",
		pkg: toolkit + "/backend/jc4880", folder: "backend/jc4880", target: "targets/jc4880p443.json", args: []string{"-serial=usb"},
	},
	{
		Name: "xiao-tft76x284", Title: `Seeed XIAO RP2350 with a 2.25" ST7789P3`, Format: "uf2",
		Hint: "It has no touch. Hold B while you plug it in, then copy the file to the drive that appears.",
		pkg:  toolkit + "/backend/xiao/tft76x284", target: "xiao-rp2350", noTouch: true,
	},
}

// wrapper is the program around an app on the board.
func (b *board) wrapper() prepare.Wrapper {
	pointer := "board"
	if b.noTouch {
		pointer = "nil"
	}
	return prepare.Wrapper{OnlyNew: true, Imports: []string{toolkit, b.pkg, "time"}, Main: `package main

import (
	playgroundTime "time"

	playgroundWidgets "` + toolkit + `"
	playgroundBoard "` + b.pkg + `"
)

func main() {
	playgroundTime.Sleep(playgroundTime.Second) // let a USB serial port come back
	println("starting")
	board, err := playgroundBoard.Open()
	if err == nil {
		println("running")
		err = playgroundWidgets.NewApp(board, ` + pointer + `, New()).Run()
	}
	for { // only after an error
		println("FAIL", err.Error())
		playgroundTime.Sleep(playgroundTime.Second)
	}
}
`}
}

// tinygo builds programs with TinyGo, which has to be on this computer.
type tinygo struct {
	repo    string // the folder of the toolkit
	version string
	root    string
	goLine  string // such as "go 1.27.5", from the toolkit's go.mod
}

var errNoTinyGo = errors.New("TinyGo isn't installed: https://tinygo.org/getting-started/install/")

func findTinyGo(repo string) (*tinygo, error) {
	if _, err := exec.LookPath("tinygo"); err != nil {
		return nil, errNoTinyGo
	}
	version, err := run("", "tinygo", "version")
	if err != nil {
		return nil, err
	}
	root, err := run("", "tinygo", "env", "TINYGOROOT")
	if err != nil {
		return nil, err
	}
	words := strings.Fields(string(version)) // "tinygo version 0.45.0 linux/amd64 ..."
	if len(words) < 3 {
		return nil, fmt.Errorf("tinygo version said %q", version)
	}
	module, err := os.ReadFile(filepath.Join(repo, "go.mod"))
	if err != nil {
		return nil, err
	}
	return &tinygo{
		repo: repo, version: words[2], root: strings.TrimSpace(string(root)),
		goLine: string(regexp.MustCompile(`(?m)^go .*$`).Find(module)),
	}, nil
}

// build makes a program for a board, or for the browser if b is nil. Problems
// are those of the app; err is anything else.
func (t *tinygo) build(ctx context.Context, b *board, files []prepare.File) (program []byte, problems []prepare.Problem, err error) {
	var p prepare.Program
	if b == nil {
		p = prepare.Make(files)
	} else {
		p = prepare.MakeFor(files, b.wrapper())
	}
	for _, i := range p.Imports {
		// This also keeps out "C", which could read any file.
		if i.File != prepare.MainFile && !slices.Contains(standard, i.Path) && !slices.Contains(toolkitPackages, i.Path) && i.Path != "unsafe" {
			p.Problems = append(p.Problems, prepare.Problem{File: i.File, Line: i.Line, Col: i.Col,
				Text: "package " + i.Path + " isn't available in the playground"})
		}
	}
	if len(p.Problems) > 0 {
		return nil, p.Problems, nil
	}

	dir, err := os.MkdirTemp("", "tinywidget-app")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(dir)
	module := "module app\n\n" + t.goLine + "\n"
	for _, m := range [][2]string{{toolkit, ""}, {toolkit + "/backend/jc4880", "backend/jc4880"}} {
		module += fmt.Sprintf("\nrequire %s v0.1.0\nreplace %[1]s => %q\n", m[0], filepath.Join(t.repo, filepath.FromSlash(m[1])))
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(module), 0o600); err != nil {
		return nil, nil, err
	}
	for _, f := range p.Files {
		if err := os.WriteFile(filepath.Join(dir, f.Name), []byte(f.Text), 0o600); err != nil {
			return nil, nil, err
		}
	}

	args, out := []string{"build", "-no-debug", "-target=wasm"}, "app.wasm"
	if b != nil {
		args, out = append([]string{"build", "-target=" + b.target}, b.args...), "app."+b.Format
		if b.folder != "" {
			// Targets name their linker script from the folder of the build.
			from := os.DirFS(filepath.Join(t.repo, filepath.FromSlash(b.folder), "targets"))
			if err := os.CopyFS(filepath.Join(dir, "targets"), from); err != nil {
				return nil, nil, err
			}
		}
	}
	c := exec.CommandContext(ctx, "tinygo", append(args, "-o", out, ".")...)
	c.Dir = dir
	c.Env = append(os.Environ(), "GOFLAGS=", "GOPROXY=off", "GOWORK=off", "GOOS=", "GOARCH=")
	said, err := c.CombinedOutput()
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	if err != nil {
		return nil, compilerProblems(string(said), p.Files), nil
	}
	program, err = os.ReadFile(filepath.Join(dir, out))
	return program, nil, err
}

var problemLine = regexp.MustCompile(`^(?:.*[/\\])?([^/\\:]+\.go):(\d+):(?:(\d+):)? (.*)$`)

// compilerProblems reads what TinyGo printed, such as "./a.go:3:5: undefined: x".
func compilerProblems(said string, files []prepare.File) (all []prepare.Problem) {
	for line := range strings.Lines(said) {
		line = strings.TrimRight(line, "\r\n")
		m := problemLine.FindStringSubmatch(line)
		switch {
		case m != nil && slices.ContainsFunc(files, func(f prepare.File) bool { return f.Name == m[1] }):
			n, _ := strconv.Atoi(m[2])
			col, _ := strconv.Atoi(m[3])
			all = append(all, prepare.Problem{File: m[1], Line: n, Col: max(col, 1), Text: m[4]})
		case strings.HasPrefix(line, "\t") && len(all) > 0:
			all[len(all)-1].Text += "\n" + strings.TrimSpace(line)
		case strings.TrimSpace(line) != "" && !strings.HasPrefix(line, "# "):
			all = append(all, prepare.Problem{Text: line})
		}
	}
	if len(all) == 0 {
		all = []prepare.Problem{{Text: "TinyGo stopped without saying why."}}
	}
	return all
}

// boardsOnline tells the page what it can do about boards.
type boardsOnline struct {
	Boards []board `json:"boards"`
	// TinyGo is its version, if the website has anything made with it.
	TinyGo string `json:"tinygo,omitempty"`
	// Server is where TinyGo builds what people write, or "".
	Server string `json:"server,omitempty"`
	// Ready are the examples that are there as programs for each board.
	Ready []string `json:"ready"`
}

func (o boardsOnline) text() []byte {
	if o.Ready == nil {
		o.Ready = []string{}
	}
	text, _ := json.Marshal(o)
	return text
}

// firmware builds the examples for all boards. The names of the files are
// "sunton-3248s035c/gallery.bin" and so on.
func (t *tinygo) firmware(shown []exampleOnline) (map[string][]byte, error) {
	files := map[string][]byte{}
	// One after the other: each takes a lot of memory, and most of the CPU.
	for i := range boards {
		for _, e := range shown {
			fmt.Printf("%s for the %s\n", e.Name, boards[i].Title)
			data, problems, err := t.build(context.Background(), &boards[i], e.Files)
			if err != nil {
				return nil, err
			}
			if len(problems) > 0 {
				return nil, fmt.Errorf("%s for %s: %+v", e.Name, boards[i].Name, problems)
			}
			files[boards[i].Name+"/"+e.Name+".bin"] = compressed(data)
		}
	}
	return files, nil
}

// frame is the frame for apps with TinyGo's glue code in place of Go's.
func (t *tinygo) frame(page []byte) ([]byte, error) {
	glue, err := os.ReadFile(filepath.Join(t.root, "targets", "wasm_exec.js"))
	return bytes.Replace(page, []byte("/* wasm_exec.js */"), glue, 1), err
}
