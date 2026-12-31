package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestFind(t *testing.T) {
	apps, err := find("../..", []string{"./examples/...", "./paint", "./cmd/pad", "./backend/web/..."})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, a := range apps {
		got = append(got, a.Name)
	}
	if want := []string{"examples/counter", "examples/elements", "examples/form", "examples/gallery", "backend/web/cmd/pairing", "backend/web/cmd/wifi"}; !slices.Equal(got, want) {
		t.Errorf("found %q, want %q", got, want)
	}
	if apps, err := find("../..", []string{"./examples/form"}); err != nil || len(apps) != 1 || apps[0].Name != "form" {
		t.Error(apps, err)
	}
	if apps, err := find("../..", []string{"./nothing/here"}); err == nil {
		t.Error("no error, but", apps)
	}
}

func TestProblems(t *testing.T) {
	dir := t.TempDir()
	got := problems(dir, "# some/package\n./a/b.go:12:5: undefined: x\n./a/b.go:14:2: cannot use y\n\thave int\n\twant string\nc.go:3: old\ntoo many errors\n")
	want := []problem{
		{"./a/b.go", filepath.Join(dir, "a/b.go"), 12, 5, "undefined: x"},
		{"./a/b.go", filepath.Join(dir, "a/b.go"), 14, 2, "cannot use y\nhave int\nwant string"},
		{"c.go", filepath.Join(dir, "c.go"), 3, 0, "old"},
		{Text: "too many errors"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("%+v", got)
	}
}

// TestEdit changes an app in a module of its own, breaks it and repairs it.
func TestEdit(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const source = "package my\n\nimport tw \"" + toolkit + "\"\n\nfunc New() tw.Widget { return &tw.Text{Data: \"one\"} }\n"
	write("go.mod", "module my\n\ngo 1.27.5\n\nrequire "+toolkit+" v0.0.0\n\nreplace "+toolkit+" => "+root+"\n")
	write("app.go", source)
	apps, err := find(dir, []string{"."})
	if err != nil || len(apps) != 1 {
		t.Fatal(apps, err)
	}

	p := newPad(apps, t.TempDir())
	go p.work(t.Context(), 20*time.Millisecond)
	server := httptest.NewServer(p.handler())
	defer server.Close()
	events, err := http.Get(server.URL + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer events.Body.Close()
	lines := bufio.NewScanner(events.Body)
	// wait returns the status after the next build.
	wait := func() (s status) {
		t.Helper()
		for built := false; lines.Scan(); {
			text, ok := strings.CutPrefix(lines.Text(), "data: ")
			if !ok {
				continue
			}
			s = status{}
			if err := json.Unmarshal([]byte(text), &s); err != nil {
				t.Fatal(err)
			}
			if built = built || s.Building; built && !s.Building {
				return s
			}
		}
		t.Fatal("no more events")
		return
	}

	first := wait()
	if first.Version == 0 || len(first.Problems) > 0 {
		t.Fatalf("%+v", first)
	}
	write("app.go", strings.Replace(source, `"one"`, `1`, 1))
	broken := wait()
	if broken.Version != first.Version || len(broken.Problems) != 1 || broken.Problems[0].Line != 5 ||
		broken.Problems[0].Path != filepath.Join(dir, "app.go") {
		t.Fatalf("%+v", broken)
	}
	write("app.go", strings.Replace(source, "one", "two", 1))
	if s := wait(); s.Version == first.Version || len(s.Problems) > 0 {
		t.Fatalf("%+v", s)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Error("left something in the app's folder:", entries)
	}

	for path, want := range map[string]string{"/": "text/html", "/app": "text/html", "/wasm_exec.js": "javascript", "/app.wasm": "application/wasm"} {
		r, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if got := r.Header.Get("Content-Type"); r.StatusCode != 200 || !strings.Contains(got, want) {
			t.Error(path, r.Status, got)
		}
	}
	r, _ := http.NewRequest("GET", server.URL+"/", nil)
	r.Host = "evil.example:80"
	if answer, err := http.DefaultClient.Do(r); err != nil || answer.StatusCode != http.StatusForbidden {
		t.Error("another host name was let in", err)
	}
}
