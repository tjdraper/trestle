// Bundles the transcript into build/bundle, the folder both apps embed. Fails on any warning,
// since esbuild itself only fails on errors.
//
// `node build.js --dev` also builds build/dev, a page that plays the app's part with the protocol's
// fixtures and sample sessions, and serves it on localhost for working in a browser.
import { copyFile, mkdir, readdir, readFile, rm } from "node:fs/promises";
import { build, context } from "esbuild";

const dev = process.argv.includes("--dev");
const outdir = "build/bundle";

await rm(outdir, { recursive: true, force: true });
await mkdir(outdir, { recursive: true });

// An IIFE rather than an ES module, since Chromium, and so Qt WebEngine, refuses a module script
// on a page loaded from a file.
const options = {
    bundle: true,
    format: "iife",
    target: ["safari26", "chrome130"],
    minify: true,
    logLevel: "warning",
};

const result = await build({ ...options, entryPoints: ["src/transcript.ts", "src/transcript.css"], outdir });
await copyFile("src/index.html", `${outdir}/index.html`);
// The Linux app's Quick Look window. The Apple apps use the system's Quick Look, and don't carry it.
const quickLook = await build({ ...options, entryPoints: ["src/quickLook/quickLook.ts", "src/quickLook/quickLook.css"], outdir });
await copyFile("src/quickLook/index.html", `${outdir}/quickLook.html`);

if (result.warnings.length > 0 || quickLook.warnings.length > 0) {
    process.exit(1);
}

if (dev) {
    const devdir = "build/dev";
    await rm(devdir, { recursive: true, force: true });
    await mkdir(devdir, { recursive: true });
    for (const file of ["transcript.js", "transcript.css"]) {
        await copyFile(`${outdir}/${file}`, `${devdir}/${file}`);
    }
    for (const file of ["index.html", "dev.css"]) {
        await copyFile(`dev/${file}`, `${devdir}/${file}`);
    }

    const fixturesDir = "../Protocol/fixtures";
    const fixtures = {
        name: "fixtures",
        setup(plugin) {
            plugin.onResolve({ filter: /^virtual:fixtures$/ }, () => ({ path: "fixtures", namespace: "fixtures" }));
            plugin.onLoad({ filter: /.*/, namespace: "fixtures" }, async () => {
                const names = (await readdir(fixturesDir)).filter((name) => name.endsWith(".json")).sort();
                const list = await Promise.all(
                    names.map(async (name) => ({
                        name: name.replace(/\.json$/, ""),
                        ...JSON.parse(await readFile(`${fixturesDir}/${name}`, "utf8")),
                    })),
                );
                return { contents: JSON.stringify(list), loader: "json" };
            });
        },
    };
    const devContext = await context({ ...options, minify: false, entryPoints: ["dev/dev.ts"], outdir: devdir, plugins: [fixtures] });
    await devContext.rebuild();
    const { port } = await devContext.serve({ servedir: devdir, host: "127.0.0.1", port: Number(process.env.PORT) || 8417 });
    console.log(`Transcript dev page: http://127.0.0.1:${port}/`);
}
