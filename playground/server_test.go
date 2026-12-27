package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tinywidget/tinywidget/playground/prepare"
)

func TestServerRefuses(t *testing.T) {
	s := newServer(&tinygo{}) // building with it would fail with another answer
	const good = `{"files":[{"name":"a.go","text":"package a"}]}`
	for _, c := range []struct {
		what, method, host, origin, body string
		want                             int
	}{
		{"GET", "GET", "localhost:1", "http://localhost:1", good, http.StatusMethodNotAllowed},
		{"no origin", "POST", "localhost:1", "", good, http.StatusForbidden},
		{"another website", "POST", "localhost:1", "https://example.com", good, http.StatusForbidden},
		{"another port", "POST", "localhost:1", "http://localhost:2", good, http.StatusForbidden},
		{"a name that leads here", "POST", "example.com:1", "http://example.com:1", good, http.StatusForbidden},
		{"a path", "POST", "localhost:1", "http://localhost:1", `{"files":[{"name":"../a.go","text":""}]}`, http.StatusBadRequest},
		{"another kind of file", "POST", "localhost:1", "http://localhost:1", `{"files":[{"name":"go.mod","text":""}]}`, http.StatusBadRequest},
		{"the added file", "POST", "localhost:1", "http://localhost:1", `{"files":[{"name":"` + prepare.MainFile + `","text":""}]}`, http.StatusBadRequest},
		{"no files", "POST", "127.0.0.1:1", "http://127.0.0.1:1", `{}`, http.StatusBadRequest},
		{"no such board", "POST", "[::1]:1", "http://[::1]:1", `{"board":"x",` + good[1:], http.StatusBadRequest},
		{"too much", "POST", "localhost:1", "http://localhost:1", `{"board":"` + strings.Repeat("x", mostCode) + `"}`, http.StatusBadRequest},
	} {
		r := httptest.NewRequest(c.method, "http://"+c.host+buildPath, strings.NewReader(c.body))
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s: %d %s, not %d", c.what, w.Code, w.Body, c.want)
		}
	}
}

// TestProblemsWithoutTinyGo has only apps that never get to the compiler.
func TestProblemsWithoutTinyGo(t *testing.T) {
	for text, want := range map[string]string{
		"package a\nfunc main() {}":                     "instead of main",
		"package a\nimport \"os\"\nfunc New() int":      "package os isn't available",
		"package a\nimport \"C\"\nfunc New() int":       "package C isn't available",
		"package a\nimport _ \"embed\"\nfunc New() int": "package embed isn't available",
		"package a\nfunc New(":                          "expected",
	} {
		_, problems, err := (&tinygo{}).build(context.Background(), &boards[0], []prepare.File{{Name: "a.go", Text: text}})
		if err != nil || len(problems) == 0 || !strings.Contains(problems[0].Text, want) {
			t.Errorf("%q: %+v, %v", text, problems, err)
		}
	}
}

// TestTinyGo builds a small app for the browser and for one board of each
// module.
func TestTinyGo(t *testing.T) {
	repo, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	tiny, err := findTinyGo(repo)
	if err == errNoTinyGo || testing.Short() {
		t.Skip("takes TinyGo and time")
	} else if err != nil {
		t.Fatal(err)
	}
	app := func(text string) []prepare.File {
		return []prepare.File{{Name: "app.go", Text: "package app\n\nimport tw \"" + toolkit + "\"\n\nfunc New() tw.Widget { return " + text + " }\n"}}
	}
	for _, name := range []string{"", "sunton-3248s035c", "jc4880p443"} {
		var b *board
		if i := slices.IndexFunc(boards, func(b board) bool { return b.Name == name }); i >= 0 {
			b = &boards[i]
		}
		program, problems, err := tiny.build(context.Background(), b, app(`&tw.Text{Data: "hello"}`))
		start := "\x00asm"
		if b != nil {
			start = "\xe9"
		}
		if err != nil || len(problems) > 0 || !strings.HasPrefix(string(program), start) {
			t.Errorf("%q: %d bytes, %+v, %v", name, len(program), problems, err)
		}
	}
	_, problems, err := tiny.build(context.Background(), nil, app("missing"))
	if err != nil || len(problems) != 1 || problems[0].File != "app.go" || problems[0].Line != 5 {
		t.Errorf("a mistake: %+v, %v", problems, err)
	}
}

func TestCompilerProblems(t *testing.T) {
	got := compilerProblems("# app\n./a.go:3:5: undefined: x\n\tmore\n/tmp/y/b.go:7: bad\ntinygo: oh\n", []prepare.File{{Name: "a.go"}, {Name: "b.go"}})
	want := []prepare.Problem{{File: "a.go", Line: 3, Col: 5, Text: "undefined: x\nmore"}, {File: "b.go", Line: 7, Col: 1, Text: "bad"}, {Text: "tinygo: oh"}}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%+v, not %+v", got[i], want[i])
		}
	}
}
