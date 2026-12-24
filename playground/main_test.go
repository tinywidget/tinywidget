package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tinywidget/tinywidget/playground/prepare"
)

// TestExamples checks that the playground can do all that the examples need.
func TestExamples(t *testing.T) {
	can := strings.Join(append(toolkitPackages, standard...), " ") + " "
	for _, name := range examples {
		files, err := filepath.Glob("../examples/" + name + "/*.go")
		if err != nil || len(files) == 0 {
			t.Fatal(name, "has no files", err)
		}
		var sources []prepare.File
		for _, f := range files {
			if text, err := os.ReadFile(f); err != nil {
				t.Fatal(err)
			} else if !strings.HasSuffix(f, "_test.go") {
				sources = append(sources, prepare.File{Name: filepath.Base(f), Text: string(text)})
			}
		}
		p := prepare.Make(sources)
		if len(p.Problems) > 0 {
			t.Errorf("%s: %+v", name, p.Problems)
		}
		for _, i := range p.Imports {
			if !strings.Contains(can, i.Path+" ") {
				t.Errorf("%s imports %s", name, i.Path)
			}
		}
	}
}

func TestCleanOnlyItsOwn(t *testing.T) {
	dir := t.TempDir()
	other := filepath.Join(dir, "photo")
	if err := os.WriteFile(other, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if clean(dir) == nil {
		t.Error("would empty any folder")
	}
	if _, err := os.Stat(other); err != nil {
		t.Error(err)
	}
	if err := os.WriteFile(filepath.Join(dir, mark), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := clean(dir); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(other); err == nil {
		t.Error("left something old")
	}
}
