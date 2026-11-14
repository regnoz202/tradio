import { build } from "esbuild";
import { cpSync, mkdirSync, rmSync } from "node:fs";
import { join } from "node:path";

const targets = [
  { name: "chromium", backgroundFormat: "esm" },
  { name: "firefox", backgroundFormat: "iife" },
];

for (const target of targets) {
  const out = join("dist", target.name);
  rmSync(out, { recursive: true, force: true });
  mkdirSync(out, { recursive: true });
  await build({ entryPoints: ["src/background.ts"], bundle: true, format: target.backgroundFormat, target: "es2022", outfile: join(out, "background.js") });
  await build({ entryPoints: ["src/popup.ts"], bundle: true, format: "iife", target: "es2022", outfile: join(out, "popup.js") });
  cpSync(`manifest.${target.name}.json`, join(out, "manifest.json"));
  cpSync("src/popup.html", join(out, "popup.html"));
  cpSync("src/popup.css", join(out, "popup.css"));
  cpSync("icons", join(out, "icons"), { recursive: true });
  cpSync("_locales", join(out, "_locales"), { recursive: true });
  console.log(`built ${out}`);
}
