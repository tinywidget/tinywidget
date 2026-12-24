package prepare

import (
	"strings"
	"testing"
)

func TestMake(t *testing.T) {
	const app = "// Package app is one.\npackage app\n\nimport tw \"github.com/tinywidget/tinywidget\"\n\nfunc New() tw.Widget { return nil }\n"
	p := Make([]File{{"app.go", app}, {"more.go", "package app\n\nvar x = 1\n"}})
	if len(p.Problems) > 0 || len(p.Files) != 3 || len(p.Imports) != 2 {
		t.Fatalf("%+v", p)
	}
	if want := strings.Replace(app, "\npackage app\n", "\npackage main\n", 1); p.Files[0].Text != want {
		t.Errorf("%q", p.Files[0].Text)
	}
	if i := p.Imports[0]; i.Path != "github.com/tinywidget/tinywidget" || i.File != "app.go" || i.Line != 4 || i.Col != 11 {
		t.Errorf("%+v", i)
	}
	if p := Make([]File{{"a.go", "package main\n\nfunc main() {}\n"}}); len(p.Files) != 1 || len(p.Problems) > 0 {
		t.Errorf("%+v", p)
	}
}

func TestMakeProblems(t *testing.T) {
	for _, c := range []struct {
		files []File
		line  int
		text  string
	}{
		{[]File{{"a.go", "package a\n\nfunc New( {}\n"}}, 3, "expected"},
		{[]File{{"a.go", ""}}, 1, "expected 'package'"},
		{[]File{{"a.go", "package a\n\nvar x = 1\n"}}, 1, "write a function New"},
		{[]File{{"a.go", "package a\n\nfunc New(x int) any { return x }\n"}}, 3, "arguments"},
		{[]File{{"a.go", "package a\n\nfunc New() any { return 1 }\n"}, {"b.go", "\npackage b\n"}}, 2, "package b"},
		{nil, 1, "write a function New"},
	} {
		p := Make(c.files)
		if len(p.Problems) == 0 || p.Problems[0].Line != c.line || !strings.Contains(p.Problems[0].Text, c.text) || p.Files != nil {
			t.Errorf("%v: %+v", c.files, p)
		}
	}
}
