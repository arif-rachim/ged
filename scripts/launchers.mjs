// Writes bin/ launchers that start each npm package's programs with the
// bundled node: a shell script on Unix, a .cmd file on Windows. npm's own
// .bin links are made for the machine that ran npm, not the target.
//
//   node launchers.mjs <stage> <goos> <package>...
import { readFileSync, writeFileSync, chmodSync } from "node:fs";
import { join } from "node:path";

const [stage, goos, ...pkgs] = process.argv.slice(2);
const windows = goos === "windows";

for (const pkg of pkgs) {
  const dir = join(stage, "servers", "node_modules", pkg);
  const meta = JSON.parse(readFileSync(join(dir, "package.json"), "utf8"));
  let bins = meta.bin ?? {};
  if (typeof bins === "string") bins = { [meta.name.split("/").pop()]: bins };
  for (const [name, rel] of Object.entries(bins)) {
    const script = `servers/node_modules/${pkg}/${rel.replace(/^\.\//, "")}`;
    if (windows) {
      const win = script.replaceAll("/", "\\");
      writeFileSync(join(stage, "bin", `${name}.cmd`),
        `@echo off\r\n"%~dp0..\\node\\node.exe" "%~dp0..\\${win}" %*\r\n`);
    } else {
      const file = join(stage, "bin", name);
      writeFileSync(file,
        `#!/bin/sh\nd=$(cd "$(dirname "$0")/.." && pwd)\nexec "$d/node/bin/node" "$d/${script}" "$@"\n`);
      chmodSync(file, 0o755);
    }
    console.log(`  bin/${name}${windows ? ".cmd" : ""} -> ${script}`);
  }
}
