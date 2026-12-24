// The editor of the playground, made of CodeMirror. "npm run build" puts all of
// it in ../site/editor.js, so that the website needs no other server.
import { basicSetup } from "codemirror";
import { autocompletion, snippet, startCompletion } from "@codemirror/autocomplete";
import { EditorState, Prec } from "@codemirror/state";
import { EditorView, hoverTooltip, keymap } from "@codemirror/view";
import { indentWithTab } from "@codemirror/commands";
import { indentUnit, syntaxHighlighting } from "@codemirror/language";
import { go, localCompletionSource } from "@codemirror/lang-go";
import { setDiagnostics } from "@codemirror/lint";
import { classHighlighter } from "@lezer/highlight";
import { complete, explain, importChange, imports } from "./complete.js";

const icons = { struct: "class", field: "property", value: "keyword" };

// about is what the popups say about a name.
function about({ signature, doc }) {
  const box = document.createElement("div"), code = document.createElement("code");
  box.className = "about";
  code.textContent = signature;
  box.append(code);
  if (doc) {
    const p = document.createElement("p");
    p.textContent = doc.replace(/([^\n])\n(?=[^\s-])/g, "$1 ");
    box.append(p);
  }
  return box;
}

function put(option) {
  return (view, completion, from, to) => {
    // Tab goes from one place to fill in to the next, and at last behind all.
    const end = option.code.includes("${") && !option.more ? "${}" : "";
    snippet(option.code + end)(view, completion, from, to);
    for (const path of option.needs) {
      const text = view.state.doc.toString();
      const change = ![...imports(view.words, text).values()].includes(path) && importChange(text, path);
      if (change) view.dispatch({ changes: change });
    }
    if (option.more) startCompletion(view);
  };
}

export class Editor {
  // changed is called after each change by a person. commands is an object of
  // keys, such as "Mod-Enter", and functions.
  constructor(parent, changed, commands) {
    this.files = [];
    this.words = undefined; // of the toolkit, from words.json, once they are there
    this.at = 0;
    // Those of the Go language: someone's own names, and the keywords. Neither
    // is of use where only a name of the toolkit can follow.
    const own = (c) => this.complete(c)?.only === "toolkit" ? null : localCompletionSource(c);
    const keywords = (c) => this.complete(c)?.only ? null
      : c.state.languageDataAt("autocomplete", c.pos).find((s) => s !== localCompletionSource)?.(c) ?? null;
    const sources = [(c) => this.complete(c), own, keywords];
    this.make = (text) => EditorState.create({
      doc: text,
      extensions: [
        Prec.highest(keymap.of(Object.entries(commands).map(([key, f]) => ({ key, run: () => (f(), true) })))),
        basicSetup, keymap.of([indentWithTab]), go(),
        syntaxHighlighting(classHighlighter), indentUnit.of("\t"), EditorState.tabSize.of(4),
        autocompletion({ override: sources }),
        hoverTooltip((view, pos) => this.explain(view, pos)),
        EditorView.contentAttributes.of({ "aria-label": "Source code" }),
        EditorView.updateListener.of((u) => { if (u.docChanged) changed(); }),
      ],
    });
    this.view = new EditorView({ parent });
  }

  complete({ state, pos, explicit, view }) {
    if (!this.words) return null;
    if (view) view.words = this.words;
    const found = complete(this.words, state.doc.toString(), pos, explicit);
    return found && {
      from: found.from, only: found.only,
      options: found.options.map((o) => ({
        label: o.label, detail: o.detail, type: icons[o.kind] ?? o.kind, apply: put(o),
        info: o.about && (() => about(o.about)),
        boost: o.kind === "field" ? 50 : (o.better ?? 0) * 25,
      })),
      validFor: /^&?\w*$/,
    };
  }

  explain(view, pos) {
    const found = this.words && explain(this.words, view.state.doc.toString(), pos);
    return found && { pos: found.from, end: found.to, above: true, create: () => ({ dom: about(found) }) };
  }

  // open replaces everything.
  open(files) {
    this.files = files.map((f) => ({ name: f.name, state: this.make(f.text) }));
    this.at = 0;
    this.view.setState(this.files[0].state);
  }

  // choose shows another file. Each has its own undo history.
  choose(n) {
    this.files[this.at].state = this.view.state;
    this.at = n;
    this.view.setState(this.files[n].state);
  }

  read() {
    this.files[this.at].state = this.view.state;
    return this.files.map((f) => ({ name: f.name, text: f.state.doc.toString() }));
  }

  // rewrite puts other text into the files, as a change that can be undone.
  rewrite(files) {
    this.read();
    for (const [n, f] of this.files.entries()) {
      const old = f.state.doc.toString(), text = files[n].text;
      if (old === text) continue;
      // Leave out what is the same at both ends, so that the cursor stays.
      let from = 0, end = 0;
      while (from < Math.min(old.length, text.length) && old[from] === text[from]) from++;
      while (end < Math.min(old.length, text.length) - from && old.at(-1 - end) === text.at(-1 - end)) end++;
      const change = { changes: { from, to: old.length - end, insert: text.slice(from, text.length - end) } };
      if (n === this.at) this.view.dispatch(change);
      else f.state = f.state.update(change).state;
    }
  }

  place(doc, line, col) {
    const l = doc.line(Math.min(Math.max(line, 1), doc.lines));
    // Go counts bytes.
    let left = Math.max(col, 1) - 1, at = 0;
    for (const c of l.text) {
      left -= new TextEncoder().encode(c).length;
      if (left < 0) break;
      at += c.length;
    }
    return l.from + at;
  }

  // mark underlines the problems.
  mark(problems) {
    this.read();
    for (const [n, f] of this.files.entries()) {
      const doc = f.state.doc;
      const marks = problems.filter((p) => p.file === f.name).map((p) => {
        const from = this.place(doc, p.line, p.col);
        const word = f.state.wordAt(from);
        return { from, to: Math.max(word?.to ?? from, from), severity: "error", message: p.text };
      });
      const change = setDiagnostics(f.state, marks);
      if (n === this.at) this.view.dispatch(change);
      else f.state = f.state.update(change).state;
    }
  }

  go(line, col) {
    const at = this.place(this.view.state.doc, line, col);
    this.view.dispatch({ selection: { anchor: at }, effects: EditorView.scrollIntoView(at, { y: "center" }) });
    this.view.focus();
  }
}
