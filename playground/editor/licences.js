// Collects the licences of what is in ../site/editor.js.
import { readdirSync, readFileSync, writeFileSync, existsSync } from "node:fs";
const all = new Map();
for (const scope of ["codemirror", "@codemirror", "@lezer", "@marijn", "crelt", "style-mod", "w3c-keyname"]) {
  if (!existsSync("node_modules/" + scope)) continue;
  const names = scope[0] === "@" ? readdirSync("node_modules/" + scope).map((n) => scope + "/" + n) : [scope];
  for (const name of names) {
    const text = readFileSync(`node_modules/${name}/LICENSE`, "utf8").trim();
    all.set(text, [...(all.get(text) ?? []), name]);
  }
}
writeFileSync("../../licenses/codemirror.txt", [...all].map(([text, names]) => names.join(", ") + "\n\n" + text + "\n").join("\n\n"));
