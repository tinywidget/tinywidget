// The worker has Go's compiler and linker, which are WebAssembly too. The page
// sends {id, kind, files} and gets {id, ...} back, and {progress} in between.
"use strict";

// ---- A disk in memory, as much of Node's fs as Go's tools use.

const disk = new Map(); // name -> {data, size}
const open = new Map(); // number -> {name, file, at}
let nextFile = 10;
let said = ""; // what a tool printed
const text = new TextDecoder();

const failure = (code) => Object.assign(new Error(code), { code });
const full = (path) => "/" + path.split("/").filter((p) => p && p !== ".").join("/");
const isFolder = (name) => name === "/" || [...disk.keys()].some((n) => n.startsWith(name + "/"));

function statOf(name) {
  const file = disk.get(name);
  if (!file && !isFolder(name)) throw failure("ENOENT");
  return {
    dev: 1, ino: 1, nlink: 1, uid: 0, gid: 0, rdev: 0, blksize: 4096, blocks: 0,
    size: file ? file.size : 0, mode: file ? 0o100644 : 0o040755, atimeMs: 0, mtimeMs: 0, ctimeMs: 0,
    isDirectory: () => !file,
  };
}

function resize(file, size) {
  if (size > file.data.length) {
    const more = new Uint8Array(Math.max(size, 2 * file.data.length, 1 << 16));
    more.set(file.data.subarray(0, file.size));
    file.data = more;
  } else if (size < file.size) {
    file.data.fill(0, size, file.size);
  }
  file.size = size;
}

const calls = {
  open(path, flags) {
    const name = full(path), C = fs.constants;
    let file = disk.get(name);
    if (!file) {
      if (isFolder(name)) return open.set(nextFile, { name, at: 0 }), nextFile++;
      if (!(flags & C.O_CREAT)) throw failure("ENOENT");
      disk.set(name, file = { data: new Uint8Array(0), size: 0 });
    } else if (flags & C.O_EXCL && flags & C.O_CREAT) {
      throw failure("EEXIST");
    } else if (flags & C.O_TRUNC) {
      disk.set(name, file = { data: new Uint8Array(0), size: 0 });
    }
    open.set(nextFile, { name, file, at: flags & C.O_APPEND ? file.size : 0 });
    return nextFile++;
  },
  close(n) { open.delete(n); },
  read(n, to, offset, length, position) {
    const o = open.get(n);
    if (!o) return 0; // the standard input
    if (!o.file) throw failure("EISDIR");
    const from = position ?? o.at, part = o.file.data.subarray(from, Math.min(from + length, o.file.size));
    to.set(part, offset);
    if (position === null || position === undefined) o.at += part.length;
    return part.length;
  },
  write(n, from, offset, length, position) {
    if (n === 1 || n === 2) {
      said += text.decode(from.subarray(offset, offset + length));
      return length;
    }
    const o = open.get(n);
    if (!o?.file) throw failure("EBADF");
    const at = position ?? o.at;
    if (at + length > o.file.size) resize(o.file, at + length);
    o.file.data.set(from.subarray(offset, offset + length), at);
    if (position === null || position === undefined) o.at += length;
    return length;
  },
  fstat(n) { return statOf(open.get(n)?.name ?? "/"); },
  stat(path) { return statOf(full(path)); },
  lstat(path) { return statOf(full(path)); },
  ftruncate(n, size) { resize(open.get(n).file, size); },
  truncate(path, size) { resize(disk.get(full(path)), size); },
  unlink(path) { if (!disk.delete(full(path))) throw failure("ENOENT"); },
  rename(from, to) {
    const file = disk.get(full(from));
    if (!file) throw failure("ENOENT");
    disk.delete(full(from));
    disk.set(full(to), file);
  },
  readdir(path) {
    const start = full(path) === "/" ? "/" : full(path) + "/";
    return [...new Set([...disk.keys()].filter((n) => n.startsWith(start)).map((n) => n.slice(start.length).split("/")[0]))];
  },
  mkdir() {}, rmdir() {}, chmod() {}, fchmod() {}, chown() {}, fchown() {}, lchown() {}, utimes() {}, fsync() {},
  readlink() { throw failure("EINVAL"); }, link() { throw failure("ENOSYS"); }, symlink() { throw failure("ENOSYS"); },
};

globalThis.fs = {
  constants: { O_RDONLY: 0, O_WRONLY: 1, O_RDWR: 2, O_CREAT: 64, O_EXCL: 128, O_TRUNC: 512, O_APPEND: 1024, O_DIRECTORY: 65536 },
  writeSync: (n, data) => calls.write(n, data, 0, data.length, null),
};
for (const [name, f] of Object.entries(calls)) {
  fs[name] = (...args) => {
    const done = args.pop();
    let result;
    try {
      result = f(...args);
    } catch (e) {
      if (!e.code) e.code = "EIO";
      return done(e);
    }
    done(null, result);
  };
}
globalThis.process = {
  pid: 1, ppid: 0, cwd: () => "/", chdir() {}, umask: () => 0,
  getuid: () => 0, getgid: () => 0, geteuid: () => 0, getegid: () => 0, getgroups: () => [],
};
globalThis.path = { resolve: (...parts) => full(parts.join("/")) };

const put = (name, data) => disk.set(name, { data, size: data.length });
const putText = (name, s) => put(name, new TextEncoder().encode(s));

// ---- Downloads

let manifest, ready;
const loaded = new Set(); // packages that are on the disk
const got = {}; // bytes of each big download

function progress() {
  const total = Object.values(manifest.sizes).reduce((a, b) => a + b, 0);
  postMessage({ progress: Object.values(got).reduce((a, b) => a + b, 0) / total, total });
}

// download returns the file's stream, still compressed. The name of the folder
// changes with every version, so what is in the cache is always right.
async function download(name) {
  const url = new URL(manifest.folder + "/" + name, location.href).href;
  let cache;
  try { cache = await caches.open(manifest.folder); } catch {} // not everywhere, such as in private windows
  let answer = await cache?.match(url).catch(() => undefined);
  if (!answer) {
    answer = await fetch(url);
    if (!answer.ok) throw new Error("The download of " + name + " failed: " + answer.status);
    cache?.put(url, answer.clone()).catch(() => {}); // such as without enough room
  }
  if (!(name in manifest.sizes)) return answer.body;
  return answer.body.pipeThrough(new TransformStream({
    transform(chunk, to) { got[name] = (got[name] ?? 0) + chunk.length; progress(); to.enqueue(chunk); },
  }));
}

const unpacked = async (name) => new Response((await download(name)).pipeThrough(new DecompressionStream("gzip")));
const program = async (name) => WebAssembly.compileStreaming(
  new Response((await unpacked(name)).body, { headers: { "Content-Type": "application/wasm" } }));

async function load() {
  const answer = await fetch("manifest.json", { cache: "no-cache" });
  if (!answer.ok) throw new Error("The website isn't complete: " + answer.status);
  manifest = await answer.json();
  importScripts(manifest.folder + "/wasm_exec.js");
  // Versions from before are of no use any more.
  globalThis.caches?.keys().then((names) => {
    for (const n of names) if (n.startsWith("go-") && n !== manifest.folder) caches.delete(n);
  }).catch(() => {});
  const [compiler, linker, helper, base] = await Promise.all([
    program("compile.bin"), program("link.bin"), program("helper.bin"), unpacked("base.bin").then((r) => r.arrayBuffer()),
  ]);
  for (const [name, p] of Object.entries(manifest.packages)) {
    if (!p.size) continue;
    put("/lib/" + name + ".a", new Uint8Array(base, p.start ?? 0, p.size));
    loaded.add(name);
  }
  const go = new Go();
  go.run(await WebAssembly.instantiate(helper, go.importObject)); // it goes on for ever
  return { compiler, linker };
}

function tools() {
  ready ??= load().catch((e) => { ready = undefined; for (const n in got) delete got[n]; throw e; });
  return ready;
}

// need puts packages on the disk, with all that they need.
async function need(names) {
  const all = new Set();
  const add = (name) => {
    if (all.has(name) || name === "unsafe") return;
    all.add(name);
    manifest.packages[name].needs?.forEach(add);
  };
  names.forEach(add);
  await Promise.all([...all].filter((n) => !loaded.has(n)).map(async (n) => {
    put("/lib/" + n + ".a", new Uint8Array(await (await unpacked(manifest.packages[n].file)).arrayBuffer()));
    loaded.add(n);
  }));
  return all;
}

// ---- Building

async function tool(module, ...args) {
  said = "";
  const go = new Go();
  let code = 0;
  go.argv = args;
  go.env = { GOOS: "js", GOARCH: "wasm", HOME: "/", TMPDIR: "/tmp" };
  go.exit = (n) => { code = n; };
  await go.run(await WebAssembly.instantiate(module, go.importObject));
  open.clear();
  return code;
}

// problems reads what the compiler printed, such as "a.go:3:5: undefined: x".
function problems(names) {
  const all = [];
  for (const line of said.split("\n")) {
    const m = line.match(/^(?:.*\/)?([^/:]+\.go):(\d+):(?:(\d+):)? (.*)$/);
    if (m && names.includes(m[1])) all.push({ file: m[1], line: Number(m[2]), col: Number(m[3] ?? 1), text: m[4] });
    else if (line.startsWith("\t") && all.length) all.at(-1).text += "\n" + line.trim();
    else if (line.trim()) all.push({ file: "", line: 0, col: 0, text: line });
  }
  return all.length ? all : [{ file: "", line: 0, col: 0, text: "The compiler stopped without saying why." }];
}

async function build(files) {
  const start = performance.now();
  const { compiler, linker } = await tools();
  const made = JSON.parse(playgroundMake(JSON.stringify(files)));
  if (made.problems?.length) return { problems: made.problems };
  const unknown = made.imports.filter((i) => !manifest.imports.includes(i.path));
  if (unknown.length) {
    return { problems: unknown.map((i) => ({ ...i, text: `package ${i.path} isn't available in the playground` })) };
  }
  const needed = await need(["runtime", ...made.imports.map((i) => i.path)]);
  const names = made.files.map((f) => f.name);
  for (const f of made.files) putText("/src/" + f.name, f.text);
  putText("/packages", [...needed].map((n) => `packagefile ${n}=/lib/${n}.a\n`).join(""));
  try {
    if (await tool(compiler, "compile", "-p", "main", "-complete", "-dwarf=false", "-pack", "-trimpath", "/src",
      "-importcfg", "/packages", "-o", "/main.a", ...names.map((n) => "/src/" + n))) {
      return { problems: problems(names) };
    }
    if (await tool(linker, "link", "-s", "-w", "-buildmode=exe", "-importcfg", "/packages", "-o", "/app.wasm", "/main.a")) {
      return { problems: problems(names) };
    }
    const out = disk.get("/app.wasm");
    return { wasm: out.data.slice(0, out.size).buffer, took: Math.round(performance.now() - start) };
  } finally {
    for (const n of ["/packages", "/main.a", "/app.wasm", ...names.map((n) => "/src/" + n)]) disk.delete(n);
  }
}

// One after the other, because they share the disk.
let before = Promise.resolve();
onmessage = ({ data: { id, kind, files } }) => {
  before = before.then(async () => {
    try {
      let answer = {};
      if (kind === "build") answer = await build(files);
      else await tools();
      if (kind === "format") answer = JSON.parse(playgroundFormat(JSON.stringify(files)));
      postMessage({ id, ...answer }, answer.wasm ? [answer.wasm] : []);
    } catch (e) {
      postMessage({ id, failed: String(e?.message ?? e) });
    }
  });
};
