// Finds what can be written at a place in Go code, with the words that
// ../words.go makes from the toolkit. This file knows nothing of CodeMirror.
//
// It only looks at brackets, commas and names, because code is seldom complete
// while someone types.

const expression = /&?(?:\w+\.)?\w*$/;

// imports returns the names of the imported packages, with their paths.
export function imports(words, text) {
  const all = new Map();
  for (const [, block] of text.matchAll(/^import\s*(\([^)]*\)|[^\n(]*)/gm)) {
    for (const [, name, path] of block.replace(/\/\/.*/g, "").matchAll(/(?:(\w+|\.)\s+)?"([^"\n]+)"/g)) {
      all.set(name ?? words.packages[path]?.name ?? path.split("/").at(-1), path);
    }
  }
  return all;
}

// scan reads the code up to pos. It returns undefined within a comment or a
// string, and otherwise the literal around pos:
//   open: the place of its bracket, or -1
//   type: such as {path}.Text or []{path}.Widget, if it is one of the toolkit
//   keys: the names of all fields in it, also of those after pos
//   key, start: the field that pos is in the value of, and where that begins
function scan(text, pos, names) {
  let frame = { open: -1, start: 0, keys: new Set() }, found;
  const stack = [];
  for (let i = 0; i < text.length; i++) {
    if (i >= pos && !found) found = { ...frame, frame };
    const c = text[i];
    let end = 0;
    if (c === "/" && text[i + 1] === "/") end = (text.indexOf("\n", i) + 1 || text.length + 1) - 1;
    else if (c === "/" && text[i + 1] === "*") end = text.indexOf("*/", i + 2) + 2;
    else if (c === "`") end = text.indexOf("`", i + 1) + 1;
    else if (c === '"' || c === "'") {
      for (end = i + 1; end < text.length && text[end] !== c && text[end] !== "\n"; end++) if (text[end] === "\\") end++;
      end++;
    }
    if (end || c === "`") {
      if (end <= i) end = text.length + 1; // it has no end
      // At the end of a line comment, one is still in it.
      if (!found && pos > i && (pos < end || c === "/" && text[i + 1] === "/" && pos === end)) return;
      i = end - 1;
    } else if ("{([".includes(c)) {
      stack.push(frame);
      frame = { open: i, start: i + 1, keys: new Set(), type: c === "{" ? typeBefore(text, i, names, frame) : undefined };
    } else if ("})]".includes(c)) {
      if (found?.frame === frame) break;
      frame = stack.pop() ?? { open: -1, start: 0, keys: new Set() };
    } else if (c === ",") {
      frame.start = i + 1;
      frame.key = undefined;
    } else if (c === ":" && text[i + 1] !== "=" && frame.type) {
      const key = /(?:^|\n)\s*(\w+)\s*$/.exec(text.slice(frame.start, i))?.[1];
      if (key) {
        frame.keys.add(key);
        frame.key = key;
        frame.start = i + 1;
      }
    }
  }
  return found ?? { ...frame, frame };
}

function typeBefore(text, at, names, outer) {
  const before = text.slice(Math.max(0, at - 200), at);
  if (outer.type?.startsWith("[]") && /[{,]\s*&?$/.test(before)) return outer.type.slice(2).replace(/^\*/, "");
  const m = /((?:\[\]|\*)*)(\w+)\.(\w+)(\[(?:[^[\]]|\[\w*\])+\])?\s*$/.exec(before);
  // After ")", it is what a function returns, and the bracket is of its code.
  if (!m || !names.has(m[2]) || /[\w.)]\s*$/.test(before.slice(0, m.index)) && !/\b(return|range|case)\s+$/.test(before.slice(0, m.index))) return;
  return `${m[1]}{${names.get(m[2])}}.${m[3]}${m[4] ?? ""}`;
}

const parts = (type) => /^\{(.+?)\}\.(\w+)(?:\[(.*)\])?$/.exec(type) ?? [];

function member(words, path, name) {
  return words.packages[path]?.members.find((m) => m.name === name);
}

function structAt(words, type) {
  const [, path, name, args] = parts(type ?? "");
  const m = member(words, path, name);
  if (!m?.params) return m?.fields;
  // A generic one, such as Value[int]: with the types filled in.
  const given = m.params.length === 1 ? [args] : args?.split(/,\s*/) ?? [];
  const fill = (s) => s.replace(/\b\w+\b/g, (w) => given[m.params.indexOf(w)]?.trim() || w);
  return m.fields.map((f) => ({ ...f, fill }));
}

// valuesOf returns what fits a field, and its type.
function valuesOf(words, f) {
  const type = f.fill ? f.fill(f.type) : f.type;
  const values = words.fits[type] ?? words.fits[f.type] ?? [];
  return { type, values: f.fill ? values.map((v) => ({ ...v, code: f.fill(v.code) })) : values };
}

const typeArgs = (m) => m.params ? `[${m.params.map((p) => "${" + p + "}").join(", ")}]` : "";

// A namer writes the names of packages as this file has them, and notes those
// that it still has to import.
function namer(words, names) {
  const byPath = new Map([...names].map(([name, path]) => [path, name]));
  return (code) => {
    const needs = [];
    const text = code.replace(/(?<!\$)\{([\w./-]+)\}/g, (_, path) => {
      if (byPath.has(path)) return byPath.get(path);
      if (!needs.includes(path)) needs.push(path);
      return words.packages[path]?.name ?? path.split("/").at(-1);
    });
    return { text, needs };
  };
}

function signature(m, path, write) {
  const name = write(`{${path}}.${m.name}`).text;
  if (m.kind === "struct" || m.kind === "interface") return `type ${name} ${m.kind}`;
  if (m.kind === "function") return `func ${name}${write(m.type).text.slice(4)}`;
  return (m.kind === "type" ? "type " : "") + `${name} ${write(m.type).text}`;
}

// complete returns { from, options, only }, or null. Only is "toolkit" where nothing
// else can be written, and "values" where a statement can't. An option has
//   label, kind, detail, about ({ signature, doc }), better: for the list
//   code: what to write instead of the text after from, with ${} to fill in
//   needs: the packages to import
//   more: whether to go on with a list of values
// Explicit is whether the person asked for it with a key.
export function complete(words, text, pos, explicit) {
  const names = imports(words, text);
  const at = scan(text, pos, names);
  if (!at) return null;
  const write = namer(words, names);
  const typed = expression.exec(text.slice(0, pos))[0];
  const from = pos - typed.length;
  if (/[\w.)\]"]$/.test(text.slice(0, from))) return null; // of something else, such as a.b.c
  const next = /^\s*(.?)/.exec(text.slice(pos))[1];

  // In a literal of several lines, each line ends with a comma.
  const line = text.lastIndexOf("\n", pos - 1) + 1;
  const comma = at.type && at.open < line && /^[ \t]*(\n|$)/.test(text.slice(pos)) ? "," : "";

  const fields = structAt(words, at.type);
  let since = text.slice(at.start, from);
  // A new line after a value, if only the comma was forgotten.
  const onNewLine = !at.key || /\S[ \t]*\n\s*$/.test(since);
  if (fields && onNewLine && !typed.includes(".") && !typed.includes("&")) {
    if (!/(^|\n)\s*$/.test(since) || !typed && !explicit) return null;
    const options = fields.filter((f) => !at.keys.has(f.name)).map((f) => {
      const { values, type: text } = valuesOf(words, f);
      const value = values.length === 1 ? values[0].code : "${}";
      const { text: code, needs } = next === ":" ? { text: f.name, needs: [] } : write(`${f.name}: ${value}${comma}`);
      const type = write(text).text;
      return { label: f.name, kind: "field", detail: type, code, needs, more: values.length > 1,
        about: { signature: `${f.name} ${type}`, doc: f.doc } };
    });
    return options.length ? { from, options, only: "toolkit" } : null;
  }

  // What is wanted here?
  let fits = [];
  const field = fields && at.key && !onNewLine && fields.find((f) => f.name === at.key);
  if (field) fits = valuesOf(words, field).values;
  else if (at.type?.startsWith("[]")) [fits, since] = [words.fits[at.type.slice(2)] ?? [], since.replace(/^[^]*\n/, "")];
  if (since.trim()) fits = [];
  const [, and, name] = /^(&?)(?:(\w+)\.)?/.exec(typed);
  if (!typed && !explicit && !(at.key && fits.length > 1)) return null;
  if (typed && !name && !fits.length) return null;

  const options = new Map();
  const add = (label, kind, code, better, about, detail) => {
    const { text, needs } = write(code);
    if (options.has(label)) return;
    // Someone may only change the name, before a bracket that is there.
    const short = "{([".includes(next || " ") ? text.replace(/[({[][^]*/, "") : text + comma;
    options.set(label, { label, kind, detail, code: short, needs, better, about });
  };
  for (const f of fits) {
    const m = f.path && member(words, f.path, f.name);
    const package_ = f.path && write(`{${f.path}}`).text;
    if (and && f.code[0] !== "&" || name && name !== package_) continue;
    if (!m) {
      const label = write(f.code).text.replaceAll("${}", "").replace(/\s+/g, " ").replace(/\{ \}/, "{}");
      if (!and) add(label, "value", f.code, 2);
      continue;
    }
    // An empty literal is less often what someone wants than a ready value.
    const literal = f.code.endsWith("{${}}") && f.code[0] !== "&";
    add(`${and}${package_}.${f.name}`, m.kind, f.code, literal ? 1 : 2, { signature: signature(m, f.path, write), doc: m.doc },
      m.kind === "function" ? write(m.type).text.slice(4) : undefined);
  }
  if (name) {
    // A package that isn't imported yet, unless the name is of something else.
    const path = names.get(name) ?? (new RegExp(`\\b${name}\\b(?!\\.)`).test(text) ? undefined
      : Object.keys(words.packages).find((p) => words.packages[p].name === name));
    const widgets = new Set(Object.entries(words.fits).filter(([t]) => t.endsWith("}.Widget") && t[0] === "{").flatMap(([, l]) => l.map((f) => `${f.path}.${f.name}`)));
    for (const m of words.packages[path]?.members ?? []) {
      if (and && m.kind !== "struct" && m.kind !== "variable") continue;
      const code = `${and}{${path}}.` + (m.kind === "function" ? m.code : m.name + (and && m.kind === "struct" ? typeArgs(m) + "{${}}" : ""));
      add(`${and}${name}.${m.name}`, m.kind, code, widgets.has(`${path}.${m.name}`) ? 1 : 0, { signature: signature(m, path, write), doc: m.doc },
        m.kind === "function" ? write(m.type).text.slice(4) : undefined);
    }
  }
  return options.size ? { from, options: [...options.values()], only: name ? "toolkit" : "values" } : null;
}

// explain returns { from, to, signature, doc } for the name at pos, or null.
export function explain(words, text, pos) {
  const from = pos - /\w*$/.exec(text.slice(0, pos))[0].length;
  const to = pos + /^\w*/.exec(text.slice(pos))[0].length;
  const name = text.slice(from, to), names = imports(words, text);
  const at = name && scan(text, from, names);
  if (!at) return null;
  const write = namer(words, names);
  const path = names.get(/(?:^|[^\w.])(\w+)\.$/.exec(text.slice(0, from))?.[1]);
  const m = path && member(words, path, name);
  if (m) return { from, to, signature: signature(m, path, write), doc: m.doc };
  const f = /^\s*:(?!=)/.test(text.slice(to)) && structAt(words, at.type)?.find((f) => f.name === name);
  return f ? { from, to, signature: `${name} ${write(valuesOf(words, f).type).text}`, doc: f.doc } : null;
}

// importChange returns { from, insert } to import another package.
export function importChange(text, path) {
  const block = /^import\s*\([^)]*?(?=\n?\))/m.exec(text);
  if (block) return { from: block.index + block[0].length, insert: `\n\t"${path}"` };
  const line = /^import[^\n(]*$/m.exec(text) ?? /^package\s+\w+[^\n]*$/m.exec(text);
  return line && { from: line.index + line[0].length, insert: `\n\nimport "${path}"` };
}
