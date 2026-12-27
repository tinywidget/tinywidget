import { test } from "node:test";
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { forFlash } from "../site/image.js";

// program makes one with segments of these sizes, and more after the hash.
function program(...sizes) {
  const head = Buffer.alloc(24);
  head.set([0xe9, sizes.length, 2, 0x1f]);
  head[23] = 1;
  const parts = [head];
  for (const n of sizes) {
    const s = Buffer.alloc(8 + n, 7);
    s.writeUInt32LE(n, 4);
    parts.push(s);
  }
  const size = Buffer.concat(parts).length;
  parts.push(Buffer.alloc((size & ~15) + 16 - size, 0xab));
  const hashed = Buffer.concat(parts);
  return { hashed, all: new Uint8Array(Buffer.concat([hashed, createHash("sha256").update(hashed).digest(), Buffer.from("the rest")])) };
}

test("forFlash sets the size and the hash, and nothing else", async () => {
  for (const sizes of [[4], [8, 16], [12, 100, 3]]) {
    const { hashed, all } = program(...sizes);
    const before = all.slice();
    const out = await forFlash(all, 0x20);
    hashed[3] = 0x2f;
    assert.deepEqual(Buffer.from(out), Buffer.concat([hashed, createHash("sha256").update(hashed).digest(), Buffer.from("the rest")]));
    assert.deepEqual(all, before);
  }
});

test("forFlash refuses what isn't a whole program", async () => {
  await assert.rejects(forFlash(new Uint8Array(100), 0x20));
  await assert.rejects(forFlash(program(100).all.slice(0, 90), 0x20));
});
