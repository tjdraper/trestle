import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { afterEach, test } from "node:test";
import { Window as HappyWindow } from "happy-dom";

// Loads Quick Look's built page and drives it only through its bridge, as the Linux app does. Run with
// `npm test`, which builds it first.

const html = await readFile("src/quickLook/index.html", "utf8");
const transcriptHTML = await readFile("src/index.html", "utf8");
const bundle = await readFile("build/bundle/quickLook.js", "utf8");
const pages: HappyWindow[] = [];

function openQuickLook() {
    const happy = new HappyWindow({
        settings: {
            enableJavaScriptEvaluation: true,
            suppressInsecureJavaScriptEnvironmentWarning: true,
            disableJavaScriptFileLoading: true,
            disableCSSFileLoading: true,
        },
    });
    pages.push(happy);
    const window = happy as unknown as typeof globalThis & {
        quickLook: { receive(message: unknown): void };
        trestleHost: { post(message: string): void };
    };
    const posted: { type: string; [field: string]: unknown }[] = [];
    window.trestleHost = { post: (message) => posted.push(JSON.parse(message)) };
    window.document.write(html.replace(/<script[^>]*><\/script>/, ""));
    happy.eval(bundle);
    const stage = window.document.getElementById("stage");
    assert.ok(stage);
    return { window, stage, posted };
}

afterEach(async () => {
    for (const page of pages.splice(0)) {
        await page.happyDOM.close();
    }
});

function policy(page: string): string | undefined {
    return /http-equiv="Content-Security-Policy" content="([^"]*)"/.exec(page)?.[1];
}

test("the page runs under the transcript's content security policy", () => {
    assert.equal(policy(html), "default-src 'self'; img-src blob:");
    assert.equal(policy(html), policy(transcriptHTML));
});

test("the page says it's ready", () => {
    const page = openQuickLook();

    assert.deepEqual(page.posted, [{ type: "ready" }]);
});

test("bytes of a type it doesn't draw are never given to an image", () => {
    const page = openQuickLook();

    for (const mimeType of ["image/svg+xml", "text/html", "application/pdf", ""]) {
        page.window.quickLook.receive({ type: "show", data: btoa("<svg onload='alert(1)'/>"), mimeType });
    }

    assert.equal(page.stage.querySelector("img"), null);
    assert.equal(page.posted.filter((message) => message.type === "failed").length, 4);
    assert.match(page.stage.textContent ?? "", /can’t be shown/);
});

test("space and escape ask to close", () => {
    const page = openQuickLook();

    for (const key of [" ", "Escape", "a"]) {
        page.window.document.dispatchEvent(new page.window.KeyboardEvent("keydown", { key, bubbles: true }));
    }

    assert.equal(page.posted.filter((message) => message.type === "close").length, 2);
});

test("appearance sets only custom properties", () => {
    const page = openQuickLook();

    page.window.quickLook.receive({
        type: "appearance",
        colorScheme: "dark",
        properties: { "--background": "rgb(1, 2, 3)", background: "url(https://example.com/a.png)" },
    });

    const style = page.window.document.documentElement.style;
    assert.equal(style.getPropertyValue("--background"), "rgb(1, 2, 3)");
    assert.equal(style.getPropertyValue("background"), "");
    assert.equal(page.window.document.documentElement.dataset.scheme, "dark");
});
