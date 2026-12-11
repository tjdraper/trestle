// Bundles the transcript into build/bundle, the folder both apps embed. Fails on any warning,
// since esbuild itself only fails on errors.
import { copyFile, mkdir, rm } from "node:fs/promises";
import { build } from "esbuild";

const outdir = "build/bundle";

await rm(outdir, { recursive: true, force: true });
await mkdir(outdir, { recursive: true });

// An IIFE rather than an ES module, since Chromium, and so Qt WebEngine, refuses a module script
// on a page loaded from a file.
const result = await build({
    entryPoints: ["src/transcript.ts", "src/transcript.css"],
    outdir,
    bundle: true,
    format: "iife",
    target: ["safari26", "chrome130"],
    minify: true,
    logLevel: "warning",
});
await copyFile("src/index.html", `${outdir}/index.html`);

if (result.warnings.length > 0) {
    process.exit(1);
}
