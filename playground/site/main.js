import { Editor } from "./editor.js";

const $ = (id) => document.getElementById(id);
const store = { // localStorage may be forbidden
  get(k) { try { return localStorage.getItem(k); } catch { return null; } },
  set(k, v) { try { v === null ? localStorage.removeItem(k) : localStorage.setItem(k, v); } catch {} },
};

let examples = [];
let example = ""; // the name of what is open, or "" for someone's own code
let changed = false; // since it was opened
let problems = [];

// ---- The worker with the compiler

let worker, nextId = 1;
const waiting = new Map();

function ask(kind, files) {
  if (!worker) {
    worker = new Worker("worker.js");
    worker.onmessage = ({ data }) => {
      if ("progress" in data) return loading(data);
      waiting.get(data.id)?.(data);
      waiting.delete(data.id);
    };
    worker.onerror = (e) => { // such as without enough memory
      e.preventDefault();
      worker.terminate();
      worker = undefined;
      for (const done of waiting.values()) done({ failed: e.message || "The compiler stopped." });
      waiting.clear();
    };
  }
  return new Promise((done) => {
    waiting.set(nextId, done);
    worker.postMessage({ id: nextId++, kind, files });
  });
}

let busy = false;

function loading({ progress, total }) {
  if (busy) say(progress < 1 ? `Downloading Go, ${Math.floor(progress * total / 1e6)} of ${Math.round(total / 1e6)} MB, only once…` : "Compiling…");
}

function say(text, bad) {
  $("status").textContent = text;
  $("status").className = bad ? "bad" : "";
}

// ---- The app on the right

let frame, wasm;

const screenOf = () => {
  const [, width, height, compact] = $("screen").value.match(/(\d+)x(\d+)(c?)/);
  return { width: Number(width), height: Number(height), compact: !!compact, dark: $("dark").checked };
};

function start() {
  stop();
  if (!wasm) return;
  const settings = screenOf();
  frame = document.createElement("iframe");
  frame.title = "The app";
  // Without allow-same-origin, code from others can't get at anything here.
  frame.setAttribute("sandbox", "allow-scripts");
  frame.style.setProperty("--w", settings.width);
  frame.style.setProperty("--h", settings.height);
  frame.src = "run.html";
  $("hint").hidden = true;
  $("stage").append(frame);
}

function stop() {
  frame?.remove();
  frame = undefined;
  $("printed").replaceChildren();
  $("printed").hidden = true;
}

function hint(text) {
  wasm = undefined;
  stop();
  $("hint").textContent = text;
  $("hint").hidden = false;
}

addEventListener("message", ({ source, data }) => {
  if (!frame || source !== frame.contentWindow || !data) return;
  if (data.kind === "ready") frame.contentWindow.postMessage({ kind: "run", wasm, settings: screenOf() }, "*");
  if (data.text) print(String(data.text));
  if (data.kind === "ended") {
    say("The app has stopped", true);
    // What went wrong is above the list of calls that led to it.
    const line = [...$("printed").childNodes].find((n) => n.data.startsWith("panic:"));
    if (line) {
      const range = document.createRange();
      range.selectNode(line);
      $("printed").scrollTop += range.getBoundingClientRect().top - $("printed").getBoundingClientRect().top - 8;
    }
  }
});

function print(text) {
  const box = $("printed");
  box.hidden = false;
  box.append(text.slice(0, 10000) + "\n");
  while (box.childNodes.length > 500) box.firstChild.remove();
  box.scrollTop = box.scrollHeight;
}

// ---- The code on the left

const editor = new Editor($("editor"), () => {
  if (!changed) {
    ask("prepare"); // download the compiler while they type
    // The address was for what they started from. Without it, a reload brings
    // their own code back.
    history.replaceState(null, "", location.pathname + location.search);
  }
  changed = true;
  save();
}, { "Mod-Enter": run, "Mod-s": format });

let saving;
function save() {
  clearTimeout(saving);
  saving = setTimeout(saveNow, 400);
}
function saveNow() {
  clearTimeout(saving);
  if (changed) store.set("code", JSON.stringify({ example, files: editor.read() }));
}
addEventListener("pagehide", saveNow);

function openFiles(files) {
  editor.open(files);
  changed = false;
  showProblems([]);
  tabs();
}

function tabs() {
  $("files").hidden = editor.files.length < 2;
  $("files").replaceChildren(...editor.files.map((f, n) => {
    const b = document.createElement("button");
    b.textContent = f.name;
    if (n === editor.at) b.setAttribute("aria-current", "true");
    b.onclick = () => { editor.choose(n); tabs(); };
    return b;
  }));
}

function showProblems(list) {
  problems = list;
  editor.mark(problems);
  $("problems").hidden = !problems.length;
  $("problems").replaceChildren(...problems.map((p) => {
    const line = document.createElement("p");
    if (p.line) {
      const b = document.createElement("button");
      b.textContent = p.file + ":" + p.line + ":" + p.col;
      b.onclick = () => {
        const n = editor.files.findIndex((f) => f.name === p.file);
        if (n < 0) return;
        if (n !== editor.at) { editor.choose(n); tabs(); }
        editor.go(p.line, p.col);
      };
      line.append(b, " ");
    }
    line.append(p.text);
    return line;
  }));
}

let opened = 0; // counts, so that an answer for older code is ignored

async function run() {
  if (busy) return;
  busy = true;
  $("run").disabled = true;
  const now = opened;
  say("Compiling…");
  const answer = await ask("build", editor.read());
  busy = false;
  $("run").disabled = false;
  if (now !== opened) return;
  if (answer.failed) return say(answer.failed, true);
  showProblems(answer.problems ?? []);
  if (answer.problems) return say(answer.problems.length === 1 ? "1 problem" : answer.problems.length + " problems", true);
  wasm = answer.wasm;
  start();
  say(`Built in ${(answer.took / 1000).toFixed(1)} s`);
}

async function format() {
  const now = opened, before = editor.read();
  const answer = await ask("format", before);
  if (now !== opened || JSON.stringify(before) !== JSON.stringify(editor.read())) return; // someone types on
  if (answer.failed) return say(answer.failed, true);
  editor.rewrite(answer.files);
  showProblems(answer.problems ?? []);
}

// ---- Links: #form for an example, #code/... for code

const most = 1 << 20; // bytes of code in a link

async function pack(files) {
  const stream = new Blob([JSON.stringify(files)]).stream().pipeThrough(new CompressionStream("deflate-raw"));
  const bytes = new Uint8Array(await new Response(stream).arrayBuffer());
  let s = "";
  for (const b of bytes) s += String.fromCharCode(b);
  return btoa(s).replaceAll("+", "-").replaceAll("/", "_").replace(/=+$/, "");
}

async function unpack(text) {
  const bytes = Uint8Array.from(atob(text.replaceAll("-", "+").replaceAll("_", "/")), (c) => c.charCodeAt(0));
  const reader = new Blob([bytes]).stream().pipeThrough(new DecompressionStream("deflate-raw")).getReader();
  const parts = [];
  for (let size = 0; ;) {
    const { done, value } = await reader.read();
    if (done) break;
    if ((size += value.length) > most) throw new Error("too long");
    parts.push(value);
  }
  return checked(JSON.parse(await new Blob(parts).text()));
}

// checked returns the files of a link or an older visit if they can be files.
function checked(files) {
  const names = new Set();
  if (!Array.isArray(files) || !files.length || files.length > 20) throw new Error("no files");
  for (const f of files) {
    if (typeof f?.text !== "string" || !/^[A-Za-z0-9_]{1,60}\.go$/.test(f.name) || names.has(f.name)) throw new Error("not a file");
    names.add(f.name);
  }
  return files.map(({ name, text }) => ({ name, text }));
}

$("share").onclick = async () => {
  const link = location.origin + location.pathname + "#code/" + await pack(editor.read());
  try {
    await navigator.clipboard.writeText(link);
    say("Link copied. The code is in the link itself");
  } catch {
    prompt("Copy this link. The code is in the link itself.", link);
  }
};

function choose(name) {
  opened++;
  example = name;
  $("example").value = name;
}

async function openExample(name) {
  choose(name);
  const now = opened;
  openFiles(examples.find((e) => e.name === name).files);
  hint("");
  say("");
  try {
    const answer = await fetch("examples/" + name + ".bin");
    if (!answer.ok) throw new Error(answer.status);
    const bytes = await new Response(answer.body.pipeThrough(new DecompressionStream("gzip"))).arrayBuffer();
    if (now !== opened || busy || wasm) return; // they were faster
    wasm = bytes;
    start();
  } catch {
    if (now === opened) hint("Press Run to start it.");
  }
}

async function openLink() {
  const hash = location.hash.slice(1);
  if (hash.startsWith("code/")) {
    try {
      const files = await unpack(hash.slice(5));
      choose("");
      openFiles(files);
      hint("This code came with a link. Press Run to start it.");
      say("");
      return true;
    } catch {
      say("This link is damaged", true);
    }
  } else if (examples.some((e) => e.name === hash)) {
    await openExample(hash);
    return true;
  }
  return false;
}

$("example").onchange = () => {
  const name = $("example").value;
  if (changed && !confirm("This replaces your code. Go on?")) return void ($("example").value = example);
  store.set("code", null);
  changed = false;
  history.replaceState(null, "", "#" + name);
  openExample(name);
};
addEventListener("hashchange", () => {
  if (changed && !confirm("This replaces your code. Go on?")) return;
  openLink();
});

$("run").onclick = run;
$("format").onclick = format;
$("restart").onclick = start;
$("screen").onchange = () => { store.set("screen", $("screen").value); start(); };
$("dark").onchange = () => {
  store.set("dark", $("dark").checked ? "1" : null);
  frame?.contentWindow.postMessage({ kind: "dark", dark: $("dark").checked }, "*");
};

// ---- The start

if (store.get("screen")) $("screen").value = store.get("screen");
if (!$("screen").value) $("screen").selectedIndex = 0;
$("dark").checked = store.get("dark") === "1";

try {
  examples = await (await fetch("examples.json")).json();
} catch {
  say("The website isn't complete", true);
}
// Without the words, only completion is missing.
fetch("words.json").then((r) => r.json()).then((words) => { editor.words = words; }).catch(() => {});
$("example").append(...examples.map((e) => new Option(e.name[0].toUpperCase() + e.name.slice(1), e.name)));
const own = new Option("Your code", "");
own.hidden = true;
$("example").append(own);

if (!(location.hash && await openLink())) {
  let draft;
  try {
    draft = JSON.parse(store.get("code"));
    checked(draft.files);
  } catch { draft = undefined; }
  if (draft) {
    choose(examples.some((e) => e.name === draft.example) ? draft.example : "");
    openFiles(draft.files);
    changed = true;
    hint("This is your code from the last time. Press Run to start it.");
  } else if (examples.length) {
    await openExample(examples[0].name);
  }
}
