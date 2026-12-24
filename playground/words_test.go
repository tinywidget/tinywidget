package main

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestWords(t *testing.T) {
	dir, err := run("", "go", "list", "-m", "-f", "{{.Dir}}", toolkit)
	if err != nil {
		t.Fatal(err)
	}
	var m manifest
	_, w, err := m.addPackages(string(dir[:len(dir)-1]))
	if err != nil {
		t.Fatal(err)
	}
	const tw = "{" + toolkit + "}"
	has := func(typ, code string) {
		t.Helper()
		if !slices.ContainsFunc(w.Fits[typ], func(f fit) bool { return f.Code == code }) {
			t.Errorf("%s doesn't fit %s: %+v", code, typ, w.Fits[typ])
		}
	}
	has(tw+".Widget", "&"+tw+".Column{${}}")
	has(tw+".MainAxisSize", tw+".MainAxisMin")
	has(tw+".EdgeInsets", tw+".All(${n})")
	has("*{"+toolkit+"/paint}.Icon", "{"+toolkit+"/paint/icons}.Check")
	has("func(t *"+tw+".Theme) "+tw+".Widget", "func(t *"+tw+".Theme) "+tw+".Widget {\n\treturn ${}\n}")
	has("func(string)", "func(s string) { ${} }")

	has(tw+".Widget", "&"+tw+".ValueListenableBuilder[${T}]{${}}")
	has(tw+".Sizes", tw+".Sizes{${}}")
	has(tw+".Curve", tw+".EaseIn")

	members := w.Packages[toolkit].Members
	i := slices.IndexFunc(members, func(m word) bool { return m.Name == "TextField" })
	if i < 0 || members[i].Doc == "" || len(members[i].Fields) == 0 {
		t.Fatalf("TextField: %+v", members)
	}
	for _, f := range members[i].Fields {
		if f.Name == "MaxLength" && (f.Type != "int" || f.Doc == "") {
			t.Errorf("%+v", f)
		}
		if f.Name == "Node" {
			t.Error("shows the embedded Node")
		}
	}
	if text, _ := json.Marshal(w); len(text) > 200_000 {
		t.Error("the words have", len(text), "bytes")
	}
}
