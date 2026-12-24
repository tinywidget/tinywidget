// npm test, after go run ./playground has written ../dist/words.json
import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { complete, explain, importChange } from "./complete.js";

const words = JSON.parse(readFileSync(new URL("../dist/words.json", import.meta.url)));
const head = `package app\n\nimport (\n\t"strconv"\n\n\ttw "github.com/tinywidget/tinywidget"\n)\n\n`;

// In the code, | is the cursor.
function at(code, explicit = false) {
  const text = head + code;
  const pos = text.indexOf("|", head.length);
  const r = complete(words, text.slice(0, pos) + text.slice(pos + 1), pos, explicit);
  return r && { ...r, typed: text.slice(r.from, pos), labels: r.options.map((o) => o.label), get: (l) => r.options.find((o) => o.label === l) };
}

test("members of a package", () => {
  const r = at("func New() tw.Widget {\n\treturn tw.|\n}");
  assert.ok(r.labels.includes("tw.Column") && r.labels.includes("tw.NewValue"));
  assert.equal(r.typed, "tw.");
  assert.equal(r.get("tw.Symmetric").code, "tw.Symmetric(${horizontal}, ${vertical})");
  const p = at("func New() tw.Widget {\n\treturn &tw.Fi|\n}");
  assert.equal(p.get("&tw.FilledButton").code, "&tw.FilledButton{${}}");
  assert.ok(!p.labels.includes("&tw.NewValue"));
  assert.match(p.get("&tw.FilledButton").about.doc, /main action/);
});

test("fields that are not set yet", () => {
  const r = at('var x = &tw.TextButton{L|, OnPressed: func() { a, b := 1, 2 }}');
  assert.deepEqual(r.labels, ["Label"]);
  assert.equal(r.get("Label").code, 'Label: "${}"');
  assert.equal(at("var x = &tw.TextButton{|}"), null);
  assert.deepEqual(at("var x = &tw.TextButton{|}", true).labels, ["Label", "OnPressed"]);
});

test("a comma at the end of a line", () => {
  assert.equal(at("var x = &tw.TextButton{\n\tO|\n}").get("OnPressed").code, "OnPressed: func() { ${} },");
  assert.equal(at("var x = &tw.TextButton{O|}").get("OnPressed").code, "OnPressed: func() { ${} }");
  assert.equal(at("var x = &tw.Column{\n\tM|\n}").get("MainAxisSize").code, "MainAxisSize: ${},");
  assert.ok(at("var x = &tw.Column{\n\tM|\n}").get("MainAxisSize").more);
});

test("only the name before a colon", () => {
  assert.equal(at('var x = &tw.TextButton{\n\tO|: nil,\n}').get("OnPressed").code, "OnPressed");
});

test("a line without its comma", () => {
  assert.deepEqual(at('var x = &tw.TextButton{\n\tLabel: "a"\n\tO|\n}').labels, ["OnPressed"]);
});

test("values that fit", () => {
  assert.deepEqual(at("var x = &tw.Column{MainAxisSize: |}").labels, ["tw.MainAxisMax", "tw.MainAxisMin"]);
  assert.deepEqual(at("var x = &tw.Column{MainAxisSize: M|}").labels, ["tw.MainAxisMax", "tw.MainAxisMin"]);
  const c = at("var x = &tw.Center{Child: Col|}");
  assert.equal(c.get("tw.Column").code, "&tw.Column{${}}");
  assert.ok(!c.labels.includes("tw.MainAxisMin"));
  // Here Go needs the &, even if only the name was asked for.
  assert.equal(at("var x = &tw.Center{Child: tw.Col|}").get("tw.Column").code, "&tw.Column{${}}");
  assert.equal(at("var x = &tw.Center{Child: &tw.Col|{}}").get("&tw.Column").code, "&tw.Column");
  assert.deepEqual(at("var x = &tw.TextField{ObscureText: |}").labels, ["true", "false"]);
});

test("what else can be there", () => {
  assert.equal(at("var x = &tw.Column{M|}").only, "toolkit");
  assert.equal(at("var x = tw.C|").only, "toolkit");
  assert.equal(at("var x = &tw.Center{Child: C|}").only, "values");
});

test("children", () => {
  const r = at("var x = &tw.Column{\n\tChildren: []tw.Widget{\n\t\t&tw.Text{Data: \"{,\"},\n\t\tTe|\n\t},\n}");
  assert.equal(r.get("tw.Text").code, "&tw.Text{${}},");
});

test("functions", () => {
  const r = at("var x = tw.Builder{B|}").get("Builder");
  assert.equal(r.code, "Builder: func(t *tw.Theme) tw.Widget {\n\treturn ${}\n}");
});

test("generic widgets", () => {
  assert.equal(at("var x = &tw.Center{Child: Animated|}").get("tw.AnimatedValueListenableBuilder").code, "&tw.AnimatedValueListenableBuilder[${T}]{${}}");
  assert.equal(at("func f() { return &tw.ValueL| }").get("&tw.ValueListenableBuilder").code, "&tw.ValueListenableBuilder[${T}]{${}}");
  const b = at("var x = &tw.ValueListenableBuilder[int]{\n\t|\n}", true);
  assert.equal(b.get("Value").detail, "*tw.Value[int]");
  assert.equal(b.get("Builder").code, "Builder: func(t *tw.Theme, value int, child tw.Widget) tw.Widget {\n\treturn ${}\n},");
  const a = "var x = &tw.AnimatedValueListenableBuilder[tw.EdgeInsets]{";
  assert.deepEqual(at(a + "Curve: |}").labels, ["tw.EaseIn", "tw.EaseInOut", "tw.EaseOut", "tw.Linear"]);
  assert.equal(at(a + "Curve: |}").get("tw.EaseIn").code, "tw.EaseIn");
  assert.equal(at(a + "D|}").get("Duration").code, "Duration: ${200} * time.Millisecond");
  assert.deepEqual(at(a + "D|}").get("Duration").needs, ["time"]);
  assert.match(at(a + "|}", true).get("Lerp").detail, /a tw.EdgeInsets/);
});

test("a theme's sizes", () => {
  assert.deepEqual(at("var x = &tw.Themed{Data: tw.Theme{|}}", true).labels, ["Colors", "Sizes"]);
  assert.equal(at("var x = tw.Sizes{CardR|}").get("CardRadius").code, "CardRadius: ${}");
});

test("a package that isn't imported", () => {
  const r = at("var x = &tw.Icon{Icon: |}");
  assert.deepEqual(r.get("icons.Check").needs, ["github.com/tinywidget/tinywidget/paint/icons"]);
  assert.equal(r.get("icons.Check").code, "icons.Check");
  assert.ok(at("var x = icons.|").labels.includes("icons.Check"));
  assert.equal(at("func f(icons []int) { icons.| }"), null);
  const { from, insert } = importChange(head, "a/b");
  assert.equal(head.slice(0, from) + insert + head.slice(from), head.replace("\n)", '\n\t"a/b"\n)'));
});

test("nothing where it would be in the way", () => {
  for (const code of [
    'var x = &tw.Text{Data: "tw.|"}', "// tw.|", "// tw.|\nvar x int", "/* tw.| */", "var x = `tw.|`", "var x = 'tw.|", "func f() tw.Size {\n\tW|\n}",
    "func f() (int, tw.Size) {\n\tW|\n}", "func f() {\n\tCol|\n}", "var x = a.b.C|", "var x = &tw.Text{Data: strconv.|}", "var x = &tw.Row{Spacing: |}",
    "var x = &tw.Text{Data: a + b|}", "",
  ]) assert.equal(at(code + (code.includes("|") ? "" : "|")), null, code);
});

test("half written code doesn't stop it", () => {
  for (const code of ["}})", "{{{", '"', "`", "'", "/*", "/", "&tw.", "[]tw.Widget{&", "import (", "x := tw.Text{:,:"]) {
    for (const explicit of [true, false]) at(code + "|", explicit);
  }
});

test("explain", () => {
  const code = head + 'var x = &tw.Text{MaxLines: 1, Data: "Data: "}';
  const on = (s, from = 0) => explain(words, code, code.indexOf(s, from) + 1);
  assert.equal(on("Text{").signature, "type tw.Text struct");
  assert.equal(on("MaxLines").signature, "MaxLines int");
  assert.match(on("MaxLines").doc, /no limit/);
  assert.equal(on('"Data', 0), null);
  assert.equal(on("var"), null);
});
