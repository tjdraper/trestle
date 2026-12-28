import assert from "node:assert/strict";
import { readdir, readFile } from "node:fs/promises";
import { afterEach, describe, test } from "node:test";
import { Window as HappyWindow } from "happy-dom";
import { hostile, type Notification, samplePNG, showcase } from "../dev/samples.ts";

// Loads the built bundle into a page and drives it only through the bridge, as the apps do. Run with
// `npm test`, which builds the bundle first.

interface Bridge {
    receive(message: unknown): void;
    flush(): void;
}

interface Outbound {
    type: string;
    [field: string]: unknown;
}

const html = await readFile("src/index.html", "utf8");
const bundle = await readFile("build/bundle/transcript.js", "utf8");
const pages: HappyWindow[] = [];

// `prepare` changes the page before the bundle runs in it.
function openTranscript(prepare?: (window: HappyWindow) => void) {
    const happy = new HappyWindow({
        settings: {
            // Only the transcript's own bundle is evaluated. Session content is data the tests pass in.
            enableJavaScriptEvaluation: true,
            suppressInsecureJavaScriptEnvironmentWarning: true,
            disableJavaScriptFileLoading: true,
            disableCSSFileLoading: true,
        },
    });
    pages.push(happy);
    // The page is typed as a browser's, so the tests read like code running in one.
    const window = happy as unknown as typeof globalThis & { trestle: Bridge; trestleHost: { post(message: string): void } };
    const posted: Outbound[] = [];
    window.trestleHost = { post: (message) => posted.push(JSON.parse(message)) };
    // happy-dom does no layout, so every element measures 0 px, which the virtual list never sees in a
    // real engine. A tall viewport and a nonzero height per item draw the whole session.
    Object.defineProperty(window.HTMLElement.prototype, "clientHeight", { get: () => 1_000_000 });
    window.HTMLElement.prototype.getBoundingClientRect = function (this: HTMLElement) {
        return new window.DOMRect(0, 0, 600, this.tagName === "ARTICLE" ? 40 : 0);
    } as never;
    window.document.write(html.replace(/<script[^>]*><\/script>/, ""));
    prepare?.(happy);
    happy.eval(bundle);
    const document = window.document;
    const root = document.getElementById("transcript");
    assert.ok(root);
    return {
        window,
        document,
        root,
        posted,
        receive(message: unknown) {
            window.trestle.receive(message);
            window.trestle.flush();
        },
        events(messages: Notification[]) {
            this.receive({ type: "events", messages });
        },
        text() {
            return (root.textContent ?? "").replace(/\s+/g, " ");
        },
        // Returns false when the transcript prevented the default action, such as following a link.
        click(element: Element | null | undefined): boolean {
            assert.ok(element, "nothing to click");
            return element.dispatchEvent(new window.MouseEvent("click", { bubbles: true, cancelable: true }));
        },
        sent(type: string) {
            return posted.filter((message) => message.type === type);
        },
    };
}

afterEach(async () => {
    for (const page of pages.splice(0)) {
        await page.happyDOM.close();
    }
});

function update(update: Record<string, unknown>): Notification {
    return { method: "session/event", params: { sessionId: "claude:test", update } };
}

function agentText(messageId: string, text: string): Notification {
    return update({ sessionUpdate: "agent_message_chunk", messageId, content: { type: "text", text } });
}

function buttonNamed(root: Element, label: string): Element | undefined {
    return [...root.querySelectorAll("button")].find((button) => button.textContent === label);
}

test("iPhones are told not to enlarge long lines", async () => {
    const css = await readFile("build/bundle/transcript.css", "utf8");
    assert.match(css, /html,\s*body\s*\{[^}]*-webkit-text-size-adjust:\s*100%/);
});

describe("fixtures", async () => {
    const drawn = new Set([
        "session/event",
        "session/reset",
        "permission/requested",
        "permission/resolved",
        "form/requested",
        "form/resolved",
    ]);
    const directory = "../Protocol/fixtures";
    for (const name of (await readdir(directory)).filter((file) => file.endsWith(".json")).sort()) {
        const fixture = JSON.parse(await readFile(`${directory}/${name}`, "utf8")) as {
            exchange: { connection: string; from: string; message: { method?: string; params?: Record<string, unknown> } }[];
        };
        const byConnection = new Map<string, Notification[]>();
        for (const step of fixture.exchange) {
            if (step.from === "runner" && step.message.method && drawn.has(step.message.method)) {
                const list = byConnection.get(step.connection) ?? [];
                list.push({ method: step.message.method, params: step.message.params });
                byConnection.set(step.connection, list);
            }
        }
        for (const [connection, messages] of byConnection) {
            test(`${name} as ${connection}`, () => {
                const page = openTranscript();
                page.events(messages);
                const text = page.text();

                const lastReset = messages.findLastIndex((message) => message.method === "session/reset");
                for (const [index, message] of messages.entries()) {
                    const params = message.params as { update?: Record<string, unknown> };
                    const content = params.update?.content as { text?: string } | undefined;
                    const chunk = content?.text?.replaceAll("`", "");
                    if (chunk && index > lastReset) {
                        assert.ok(text.includes(chunk.trim()), `missing “${chunk}”`);
                    }
                    const title = params.update?.sessionUpdate === "tool_call" ? String(params.update.title) : undefined;
                    if (title && index > lastReset) {
                        assert.ok(text.includes(title), `missing tool call “${title}”`);
                    }
                }
                // Text only from before a reset is gone, as after a full replay.
                for (const message of messages.slice(0, Math.max(0, lastReset))) {
                    const content = (message.params as { update?: { content?: { text?: string } } }).update?.content;
                    const chunk = content?.text?.replaceAll("`", "").trim();
                    const replayed = messages
                        .slice(lastReset)
                        .some((later) => JSON.stringify(later.params).includes(JSON.stringify(content?.text ?? "")));
                    if (chunk && !replayed) {
                        assert.ok(!text.includes(chunk), `“${chunk}” survived the reset`);
                    }
                }

                const unknown = [...page.root.querySelectorAll(".unknown .item-title code")].map((code) => code.textContent);
                assert.deepEqual(unknown, name.startsWith("07-") ? ["_example_goal_update", "_example_chart"] : []);
            });
        }
    }
});

test("the showcase draws every kind of item", () => {
    const page = openTranscript();
    page.events(showcase());
    for (const kind of ["message", "tool", "plan", "note", "subagent", "permission", "form", "unknown"]) {
        assert.ok(page.root.querySelector(`.item-${kind}`), `no ${kind} drawn`);
    }
    assert.ok(page.root.querySelector(".diff-added"), "no diff drawn");
    assert.ok(page.root.querySelector(".code-block .hl-keyword"), "no highlighted code");
    // The showcase has usage updates, which the app shows by its prompt box instead.
    assert.equal(page.root.querySelector(".item-usage"), null);
    assert.ok(!page.root.textContent?.includes("usage_update"), "usage drawn as an unknown element");
});

test("an edit's diff starts collapsed", () => {
    // Arrange
    const page = openTranscript();

    // Act
    page.events(showcase());

    // Assert
    const edits = [...page.root.querySelectorAll("details.tool")].filter((tool) => tool.querySelector(".diff"));
    assert.ok(edits.length > 0, "no edit drawn");
    assert.ok(
        edits.every((edit) => !(edit as HTMLDetailsElement).open),
        "an edit started open",
    );
});

describe("hostile content", () => {
    test("shows markup as text and runs nothing", () => {
        const page = openTranscript();
        page.events(hostile());

        assert.equal(page.document.body.dataset.pwned, undefined);
        for (const tag of ["script", "iframe", "style", "link", "b", "object", "embed", "img"]) {
            assert.equal(page.root.querySelectorAll(tag).length, 0, `a <${tag}> was built from content`);
        }
        for (const element of page.root.querySelectorAll("*")) {
            for (const attribute of element.getAttributeNames()) {
                assert.ok(!attribute.startsWith("on"), `<${element.tagName}> has ${attribute}`);
            }
        }
        const text = page.text();
        assert.ok(text.includes("<script>document.body.dataset.pwned = 'script'</script>"));
        assert.ok(text.includes('<b onclick="alert(1)">bold</b>'));
        assert.ok(text.includes("<img src=x onerror=\"document.body.dataset.pwned='title'\">"), "tool title isn't text");
    });

    test("turns no javascript: or data: link into a link", () => {
        const page = openTranscript();
        page.events(hostile());
        const hrefs = [...page.root.querySelectorAll("a")].map((link) => link.getAttribute("href"));
        assert.ok(
            hrefs.every((href) => /^(https?|mailto):/.test(href ?? "")),
            `unsafe hrefs: ${hrefs.join(", ")}`,
        );
        assert.ok(page.text().includes("a javascript link"));
    });

    test("draws no SVG, which could carry script", () => {
        const page = openTranscript();
        page.events(hostile());
        assert.ok(page.root.querySelector(".image-unavailable")?.textContent?.includes("image/svg+xml"));
    });

    test("names an unknown update kind as text", () => {
        const page = openTranscript();
        page.events(hostile());
        const kinds = [...page.root.querySelectorAll(".unknown .item-title code")].map((code) => code.textContent);
        assert.deepEqual(kinds, ["<img src=x onerror=alert(1)>"]);
    });
});

describe("links", () => {
    test("open through the app, never in the web view", () => {
        const page = openTranscript();
        page.events([agentText("m", "See [the docs](https://example.com/docs?a=1).")]);
        const link = page.root.querySelector("a");
        assert.equal(page.click(link), false, "the web view would follow the link");
        assert.deepEqual(page.sent("openLink"), [{ type: "openLink", url: "https://example.com/docs?a=1" }]);
    });

    test("a session link, bare or in Markdown, opens through the app", () => {
        const session = "trestle://session/xF1Oc0e5n7xh4gCDOJPzCbeFsDqE_gs-AlCKoxDBJHc/claude:4f9d2c1e";
        const page = openTranscript();
        page.events([agentText("m", `Open it in Trestle: ${session}.\n\nOr [the session](${session}).`)]);
        const links = [...page.root.querySelectorAll("a")];
        assert.equal(links.length, 2);
        for (const link of links) {
            assert.equal(page.click(link), false, "the web view would follow the link");
        }
        assert.deepEqual(page.sent("openLink"), [
            { type: "openLink", url: session },
            { type: "openLink", url: session },
        ]);
    });

    test("a session link is a card the app fills in with the session's title and status", () => {
        const session = "trestle://session/xF1Oc0e5n7xh4gCDOJPzCbeFsDqE_gs-AlCKoxDBJHc/claude:4f9d2c1e";
        const page = openTranscript();
        page.events([agentText("m", `${session}\n\n[the build](${session})\n\nOr \`${session}\`.`)]);
        const titles = () => [...page.root.querySelectorAll(".session-link-title")].map((title) => title.textContent);
        const before = titles();

        page.receive({ type: "sessionLink", url: session, title: "Fix the <b>build</b>", status: "Ivy · Working", tone: "working" });

        assert.deepEqual(page.sent("watchSessionLink"), [{ type: "watchSessionLink", url: session }]);
        assert.deepEqual(before, ["Session", "the build", "Session"]);
        assert.deepEqual(titles(), ["Fix the <b>build</b>", "Fix the <b>build</b>", "Fix the <b>build</b>"]);
        assert.equal(page.root.querySelector("b"), null);
        const card = page.root.querySelector(".session-link");
        assert.equal(card?.getAttribute("data-tone"), "working");
        assert.equal(card?.querySelector(".session-link-status")?.textContent, "Ivy · Working");
    });
});

describe("images", () => {
    const remote = "https://images.example/chart.png";

    test("an ACP image draws inline from its own bytes", () => {
        const page = openTranscript();
        page.events([
            update({
                sessionUpdate: "agent_message_chunk",
                messageId: "m",
                content: { type: "image", data: samplePNG(), mimeType: "image/png" },
            }),
        ]);
        const sources = [...page.root.querySelectorAll("img")].map((image) => image.getAttribute("src"));
        assert.equal(sources.length, 1);
        assert.match(sources[0] ?? "", /^blob:/);
        assert.equal(page.sent("loadImage").length, 0);
    });

    test("a Markdown image asks for nothing until a person loads it", () => {
        const page = openTranscript();
        page.events([agentText("m", `![A chart](${remote})`)]);
        assert.equal(page.root.querySelectorAll("img").length, 0);
        assert.equal(page.sent("loadImage").length, 0);
        assert.ok(page.text().includes(remote), "the full URL isn't shown");

        page.click(buttonNamed(page.root, "Load image"));
        const [request] = page.sent("loadImage");
        assert.deepEqual(request && { ...request, requestId: undefined }, { type: "loadImage", url: remote, requestId: undefined });
        assert.equal(page.sent("trustImageHost").length, 0);

        page.receive({ type: "imageLoaded", requestId: request?.requestId, data: samplePNG(), mimeType: "image/png" });
        const image = page.root.querySelector("img");
        assert.match(image?.getAttribute("src") ?? "", /^blob:/);
        assert.equal(image?.getAttribute("alt"), "A chart");
    });

    test("clicking a drawn image asks the app to preview its bytes", () => {
        const page = openTranscript();
        page.events([
            update({
                sessionUpdate: "agent_message_chunk",
                messageId: "m",
                content: { type: "image", data: samplePNG(), mimeType: "image/png" },
            }),
            agentText("n", `![A chart](${remote})`),
        ]);
        page.click(page.root.querySelector("img"));
        page.click(buttonNamed(page.root, "Load image"));
        const [request] = page.sent("loadImage");
        page.receive({ type: "imageLoaded", requestId: request?.requestId, data: samplePNG(), mimeType: "image/png" });
        page.click(page.root.querySelectorAll("img")[1] ?? null);
        assert.deepEqual(page.sent("previewImage"), [
            { type: "previewImage", data: samplePNG(), mimeType: "image/png", name: "Image" },
            { type: "previewImage", data: samplePNG(), mimeType: "image/png", name: "chart.png" },
        ]);
    });

    test("trusting a host trusts that exact host and loads the image", () => {
        const page = openTranscript();
        page.events([agentText("m", `![A chart](${remote})`)]);
        page.click(buttonNamed(page.root, "Always load images from images.example"));
        assert.deepEqual(page.sent("trustImageHost"), [{ type: "trustImageHost", host: "images.example" }]);
        assert.equal(page.sent("loadImage").length, 1);
    });

    test("a trusted host's images load without asking, and only that host's", () => {
        const page = openTranscript();
        page.receive({ type: "trustedImageHosts", hosts: ["images.example"] });
        page.events([agentText("m", `![one](${remote})\n\n![two](https://sub.images.example/b.png)`)]);
        assert.deepEqual(
            page.sent("loadImage").map((request) => request.url),
            [remote],
        );
    });

    test("an image that isn't HTTPS can't be loaded", () => {
        const page = openTranscript();
        page.receive({ type: "trustedImageHosts", hosts: ["images.example"] });
        page.events([agentText("m", "![plain](http://images.example/a.png)")]);
        assert.equal(page.sent("loadImage").length, 0);
        assert.equal(buttonNamed(page.root, "Load image"), undefined);
        assert.ok(page.text().includes("Only HTTPS images can be loaded."));
    });

    test("a fetched image that isn't a drawable type is refused", () => {
        const page = openTranscript();
        page.events([agentText("m", `![A chart](${remote})`)]);
        page.click(buttonNamed(page.root, "Load image"));
        const requestId = page.sent("loadImage")[0]?.requestId;
        page.receive({ type: "imageLoaded", requestId, data: "PHN2ZyBvbmxvYWQ9ImFsZXJ0KDEpIi8+", mimeType: "image/svg+xml" });
        assert.equal(page.root.querySelectorAll("img").length, 0);
        assert.ok(buttonNamed(page.root, "Try again"));
    });
});

describe("files from the session", () => {
    function paths(root: Element): (string | null)[] {
        return [...root.querySelectorAll(".file-path")].map((element) => element.getAttribute("title"));
    }

    test("a path in text, code, or a file link asks the app for its menu, and reads nothing", () => {
        const page = openTranscript();
        page.events([
            agentText(
                "m",
                "Saved /Users/me/Scratch/build/report.pdf. See `Sources/App.swift:12`, [the log](file:///tmp/run%201.log), and `console.log`, at https://example.com/a/b.",
            ),
        ]);
        assert.deepEqual(paths(page.root), ["/Users/me/Scratch/build/report.pdf", "Sources/App.swift", "/tmp/run 1.log"]);

        const report = page.root.querySelector(".file-path");
        assert.equal(page.click(report), false);
        assert.deepEqual(
            page.sent("fileMenu").map((message) => message.path),
            ["/Users/me/Scratch/build/report.pdf"],
        );
        assert.equal(page.root.querySelectorAll("a[href^='file:'], img").length, 0);
        assert.equal(page.sent("loadRunnerImage").length, 0);
    });

    test("a tool call's locations and a diff's file are paths", () => {
        const page = openTranscript();
        page.events([
            update({
                sessionUpdate: "tool_call",
                toolCallId: "t",
                title: "Edit",
                kind: "edit",
                status: "completed",
                locations: [{ path: "/repo/notes.md", line: 3 }],
                content: [{ type: "diff", path: "/repo/notes.md", oldText: "a\n", newText: "b\n" }],
            }),
        ]);
        assert.deepEqual(paths(page.root), ["/repo/notes.md", "/repo/notes.md"]);
    });

    test("an image the agent saved loads from the runner only once a person chooses to", () => {
        const page = openTranscript();
        page.receive({ type: "runner", name: "Clu", imagesTrusted: false });
        page.events([agentText("m", "The screenshot is at `build/shot.png`.\n\n![Chart](/tmp/chart.png)")]);
        assert.equal(page.sent("loadRunnerImage").length, 0);
        assert.equal(page.sent("loadImage").length, 0);
        assert.equal(page.root.querySelectorAll(".remote-image").length, 2);

        page.click(buttonNamed(page.root, "Load image"));
        const [request] = page.sent("loadRunnerImage");
        assert.equal(request?.path, "build/shot.png");
        page.receive({ type: "imageLoaded", requestId: request?.requestId, data: samplePNG(), mimeType: "image/png" });
        assert.match(page.root.querySelector("img")?.getAttribute("src") ?? "", /^blob:/);

        page.click(buttonNamed(page.root, "Always load images from Clu"));
        assert.equal(page.sent("trustRunnerImages").length, 1);
        assert.deepEqual(
            page.sent("loadRunnerImage").map((message) => message.path),
            ["build/shot.png", "/tmp/chart.png"],
        );
    });

    test("an image file shows once when the message also draws it as a Markdown image", () => {
        const page = openTranscript();
        page.events([agentText("m", "Saved `build/shot.png`.")]);
        page.events([agentText("m", "\n\n![Shot](build/shot.png)")]);
        assert.equal(page.root.querySelectorAll(".remote-image").length, 1);
    });

    test("a trusted runner's images load without asking", () => {
        const page = openTranscript();
        page.receive({ type: "runner", name: "Ivy", imagesTrusted: true });
        page.events([agentText("m", "Saved /tmp/out/shot.webp")]);
        assert.deepEqual(
            page.sent("loadRunnerImage").map((message) => message.path),
            ["/tmp/out/shot.webp"],
        );
    });

    describe("of a file that's saved again", () => {
        const otherPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==";
        const names = (messageId: string) => agentText(messageId, "Saved /tmp/shot.png");
        const sources = (page: ReturnType<typeof openTranscript>) =>
            [...page.root.querySelectorAll("img")].map((image) => image.getAttribute("src"));

        function openTrusted() {
            const page = openTranscript();
            page.receive({ type: "runner", name: "Ivy", imagesTrusted: true });
            return page;
        }

        function answerLast(page: ReturnType<typeof openTranscript>, data: string) {
            const requestId = page.sent("loadRunnerImage").at(-1)?.requestId;
            page.receive({ type: "imageLoaded", requestId, data, mimeType: "image/png" });
        }

        test("a newer message loads it again, and the earlier one keeps its picture", () => {
            const page = openTrusted();
            page.events([names("m1")]);
            answerLast(page, samplePNG());
            const [first] = sources(page);

            page.events([names("m2")]);
            assert.equal(page.sent("loadRunnerImage").length, 2);
            assert.deepEqual(sources(page), [first]);

            answerLast(page, otherPNG);
            const [earlier, newer] = sources(page);
            assert.equal(earlier, first);
            assert.match(newer ?? "", /^blob:/);
            assert.notEqual(newer, first);
        });

        test("a newer message keeps its own picture when its first load is answered last", () => {
            const page = openTrusted();
            page.events([names("m1")]);
            page.events([names("m2")]);
            const [old, latest] = page.sent("loadRunnerImage");
            page.receive({ type: "imageLoaded", requestId: latest?.requestId, data: otherPNG, mimeType: "image/png" });
            const [newer] = sources(page);
            page.receive({ type: "imageLoaded", requestId: old?.requestId, data: samplePNG(), mimeType: "image/png" });
            assert.equal(sources(page)[1], newer);
            assert.notEqual(sources(page)[0], newer);
        });

        test("more of the same message, and messages that arrive together, load it once", () => {
            const page = openTrusted();
            page.events([names("m1"), names("m2")]);
            answerLast(page, samplePNG());
            page.events([agentText("m2", " and it's done.\n\nLook at /tmp/shot.png again.")]);
            assert.equal(page.sent("loadRunnerImage").length, 1);
            assert.equal(sources(page).length, 3);
        });

        test("a picture that arrives keeps its placeholder's height until it has its own", () => {
            const page = openTrusted();
            page.events([names("m1")]);
            const placeholder = page.root.querySelector<HTMLElement>(".remote-image");
            assert.ok(placeholder);
            placeholder.getBoundingClientRect = () => new page.window.DOMRect(0, 0, 600, 90);
            answerLast(page, samplePNG());
            assert.equal(placeholder.style.minHeight, "90px");
            placeholder.querySelector("img")?.dispatchEvent(new page.window.Event("load"));
            assert.equal(placeholder.style.minHeight, "");
        });

        test("a file that hasn't changed shares its picture", () => {
            const page = openTrusted();
            for (const messageId of ["m1", "m2"]) {
                page.events([names(messageId)]);
                answerLast(page, samplePNG());
            }
            const [first, second] = sources(page);
            assert.ok(first);
            assert.equal(second, first);
        });

        test("a message from an earlier piece doesn't load it again", () => {
            const page = openTrusted();
            page.receive({ type: "clear", more: true });
            page.events([names("m2")]);
            answerLast(page, samplePNG());
            page.receive({ type: "earlier", messages: [names("m1")], before: "newest", more: false });
            assert.equal(page.sent("loadRunnerImage").length, 1);
            assert.equal(sources(page).length, 2);
        });

        test("one a person chose to load loads again without asking, and one they didn't still asks", () => {
            const page = openTranscript();
            page.events([names("m1")]);
            page.events([names("m2")]);
            assert.equal(page.sent("loadRunnerImage").length, 0);
            page.click(buttonNamed(page.root, "Load image"));
            answerLast(page, samplePNG());
            page.events([names("m3"), agentText("m4", "Saved /tmp/other.png")]);
            assert.deepEqual(
                page.sent("loadRunnerImage").map((message) => message.path),
                ["/tmp/shot.png", "/tmp/shot.png"],
            );
        });

        test("an image on the web is still fetched once", () => {
            const page = openTranscript();
            page.receive({ type: "trustedImageHosts", hosts: ["images.example"] });
            page.events([agentText("m1", `![one](https://images.example/chart.png)`)]);
            page.events([agentText("m2", `![one](https://images.example/chart.png)`)]);
            assert.equal(page.sent("loadImage").length, 1);
        });
    });
});

test("a subagent the Claude adapter announces in Air's form is one line that follows its state", () => {
    const page = openTranscript();
    page.events([update({ sessionUpdate: "subagent_spawned", subagentSessionId: "a47f", name: "Sleep test", task: "sleep 60" })]);
    const running = page.text();
    page.events([update({ sessionUpdate: "subagent_state_update", subagentSessionId: "a47f", state: "completed" })]);

    assert.ok(running.includes("Subagent “Sleep test” running"));
    assert.ok(page.text().includes("Subagent “Sleep test” completed"));
    assert.equal(page.root.querySelectorAll(".unknown").length, 0);
});

test("a code block numbers its lines without putting the numbers in its text", () => {
    const code = "/* one\n   two */\nconst three = 3;";
    const page = openTranscript();
    page.events([agentText("m", `\`\`\`js\n${code}\n\`\`\``)]);
    const lines = [...page.root.querySelectorAll(".code-line")];
    assert.deepEqual(
        lines.map((line) => line.getAttribute("data-line")),
        ["1", "2", "3"],
    );
    assert.equal(page.root.querySelector("pre.code")?.textContent, code);
    assert.equal(lines[1]?.querySelector(".hl-comment")?.textContent, "   two */");
});

test("a block's Copy Chunk shown by a held touch hides on another tap there or anywhere else", async () => {
    const page = openTranscript();
    page.events([agentText("m", "First paragraph.\n\nSecond paragraph.")]);
    const [first, second] = [...page.root.querySelectorAll<HTMLElement>(".markdown-block")];
    // Without a click, which a touch on plain text doesn't send on iPad and iPhone.
    const touchDown = (element: Element | null | undefined) =>
        element?.dispatchEvent(new page.window.PointerEvent("pointerdown", { bubbles: true, pointerType: "touch" }));
    const hold = async (block: HTMLElement | undefined) => {
        touchDown(block);
        block?.dispatchEvent(new page.window.TouchEvent("touchstart", { touches: [{ clientX: 5, clientY: 5 }] } as never));
        await new Promise((resolve) => setTimeout(resolve, 400));
        block?.dispatchEvent(new page.window.TouchEvent("touchend", { touches: [] } as never));
    };

    await hold(first);
    const afterHold = first?.classList.contains("pressed");
    touchDown(first);
    const afterSecondTap = first?.classList.contains("pressed");
    await hold(first);
    const afterSecondHold = first?.classList.contains("pressed");
    touchDown(first?.querySelector(".copy-button"));
    const afterTapOnButton = first?.classList.contains("pressed");
    touchDown(second);
    const afterTapElsewhere = first?.classList.contains("pressed");
    page.window.getSelection()?.selectAllChildren(first as never);
    await hold(first);
    const withTextSelected = first?.classList.contains("pressed");

    assert.equal(afterHold, true, "the held touch showed no button");
    assert.equal(afterSecondTap, false, "a second tap on the block left its button showing");
    assert.equal(afterSecondHold, true, "holding the block again showed no button");
    assert.equal(withTextSelected, false, "a tap whose end is held back while text is selected showed the button");
    assert.equal(afterTapOnButton, true, "touching the button hid it before it could copy");
    assert.equal(afterTapElsewhere, false, "a tap on another block left the first one's button showing");
});

test("a chunk's button hides while the mouse is held down on text, and never for a press on a button", () => {
    // Arrange
    const page = openTranscript();
    page.events([agentText("m", "First.\n\nSecond.\n")]);
    const block = page.root.querySelector(".markdown-block");
    const root = page.document.documentElement;
    const pointer = (type: string, target: Element | null | undefined, buttons: number, pointerType = "mouse") => {
        target?.dispatchEvent(new page.window.PointerEvent(type, { bubbles: true, pointerType, buttons }));
        return root.hasAttribute("data-mouse-down");
    };

    // Act
    const pressed = pointer("pointerdown", block, 1);
    const dragged = pointer("pointerover", block, 1);
    const released = pointer("pointerup", block, 0);
    pointer("pointerdown", block, 1);
    const releasedElsewhere = pointer("pointerover", block, 0);
    const onButton = pointer("pointerdown", block?.querySelector(".copy-button"), 1);
    const touched = pointer("pointerdown", block, 1, "touch");

    // Assert
    assert.deepEqual([pressed, dragged], [true, true]);
    assert.deepEqual([released, releasedElsewhere, onButton, touched], [false, false, false, false]);
});

test("a reply's copy buttons say whether they copy the response, a chunk, or code", () => {
    const page = openTranscript();
    page.events([agentText("m", "First paragraph.\n\nSecond paragraph.\n\n```sh\nls\n```")]);
    const buttons = [...page.root.querySelectorAll(".copy-button")].map((button) => button.textContent);
    assert.deepEqual(buttons, ["Copy Response", "Copy Chunk", "Copy Chunk", "Copy Code"]);
});

test("permission requests and forms are drawn as records, with nothing to answer them", () => {
    const page = openTranscript();
    page.events([
        {
            method: "permission/requested",
            params: {
                permissionId: "p",
                request: {
                    toolCall: { title: "rm -rf build" },
                    options: [
                        { optionId: "allow", name: "Allow", kind: "allow_once" },
                        { optionId: "reject", name: "Reject", kind: "reject_once" },
                    ],
                },
            },
        },
        { method: "form/requested", params: { formId: "f", request: { message: "Which branch?" } } },
    ]);
    const buttons = [...page.root.querySelectorAll(".item-permission button, .item-form button")].map((button) => button.textContent);
    assert.deepEqual(buttons, ["Copy", "Copy"]);
    assert.equal(page.root.querySelectorAll("input, select, textarea, form").length, 0);

    page.events([
        {
            method: "permission/resolved",
            params: { permissionId: "p", outcome: { outcome: "selected", optionId: "allow" }, answeredBy: { name: "TJ's iPhone" } },
        },
    ]);
    assert.ok(page.text().includes("Answered “Allow” on TJ's iPhone"));
});

test("Claude's questions are a line that opens to each answer, standing in for their form", () => {
    // Arrange
    const page = openTranscript();
    const meta = { claudeCode: { toolName: "AskUserQuestion" } };
    const rawInput = {
        questions: [
            { header: "Color", question: "Favorite color?", options: [{ label: "Blue" }] },
            { header: "Pets", question: "Which pets?", multiSelect: true, options: [{ label: "Cat" }] },
        ],
    };
    const request = {
        mode: "form",
        toolCallId: "ask",
        message: "Please answer the following questions.",
        requestedSchema: { type: "object", properties: { question_0: { type: "string", oneOf: [{ const: "Blue", title: "Blue" }] } } },
    };

    // Act
    page.events([
        update({ sessionUpdate: "tool_call", _meta: meta, toolCallId: "ask", title: "Asking for your input", status: "pending", rawInput }),
        { method: "form/requested", params: { formId: "f", request } },
    ]);
    const waiting = page.root.querySelector<HTMLDetailsElement>("details.questions");
    const waitingLine = waiting?.querySelector(".question-line")?.textContent;
    const formHidden = page.root.querySelector<HTMLElement>(".item-form")?.hidden;
    page.events([
        {
            method: "form/resolved",
            params: { formId: "f", response: { action: "accept", content: {} }, answeredBy: { name: "Trestle on macOS" } },
        },
        update({
            sessionUpdate: "tool_call_update",
            _meta: meta,
            toolCallId: "ask",
            status: "completed",
            content: [
                {
                    type: "content",
                    content: {
                        type: "text",
                        text: 'The user answered: "Favorite color?"="Blue", "Which pets?"="Cat, Hamster". Read the answers carefully.',
                    },
                },
            ],
        }),
    ]);

    // Assert
    assert.equal(formHidden, true, "the form's own record shows beside the questions");
    assert.equal(waiting?.open, true);
    assert.equal(waitingLine, "Asked 2 questions, waiting for your answer below");
    const answered = page.root.querySelector<HTMLDetailsElement>("details.questions");
    assert.equal(answered?.open, false);
    assert.equal(answered?.querySelector(".question-line")?.textContent, "Answered 2 questions: Blue · Cat, Hamster");
    assert.deepEqual(
        [...page.root.querySelectorAll(".question-header")].map((header) => header.textContent),
        ["Color", "Pets"],
    );
    assert.equal(page.root.querySelectorAll("input, select, textarea, form").length, 0);
});

test("Claude's questions left unanswered say they were skipped", () => {
    // Arrange
    const page = openTranscript();
    const meta = { claudeCode: { toolName: "AskUserQuestion" } };

    // Act
    page.events([
        update({
            sessionUpdate: "tool_call",
            _meta: meta,
            toolCallId: "ask",
            status: "completed",
            rawInput: { questions: [{ header: "Fruit", question: "Favorite fruit?", options: [] }] },
            content: [{ type: "content", content: { type: "text", text: "The user did not answer the questions." } }],
        }),
    ]);

    // Assert
    assert.equal(page.root.querySelector(".question-line")?.textContent, "Skipped 1 question: Favorite fruit?");
    assert.equal(page.root.querySelector(".question-answer")?.textContent, "Skipped");
});

test("another form's fields are questions answered from its content", () => {
    // Arrange
    const page = openTranscript();
    const request = {
        message: "Pick a region",
        requestedSchema: {
            type: "object",
            properties: {
                region: { type: "string", title: "Region", enum: ["us", "eu"], enumNames: ["United States", "Europe"] },
                count: { type: "integer", title: "Count" },
            },
        },
    };

    // Act
    page.events([
        { method: "form/requested", params: { formId: "f", request } },
        {
            method: "form/resolved",
            params: { formId: "f", response: { action: "accept", content: { region: "eu" } }, answeredBy: { name: "Trestle on macOS" } },
        },
    ]);

    // Assert
    assert.equal(page.root.querySelector(".question-line")?.textContent, "Answered 2 questions: Europe");
    assert.deepEqual(
        [...page.root.querySelectorAll(".question-answer")].map((answer) => answer.textContent),
        ["Left blank", "Europe"],
    );
    assert.ok(page.text().includes("Answered on Trestle on macOS"));
});

test("a streaming reply keeps the blocks it already drew", () => {
    const page = openTranscript();
    page.events([agentText("m", "First paragraph.\n\n")]);
    const first = page.root.querySelector(".message-body p");
    page.events([agentText("m", "Second ")]);
    page.events([agentText("m", "paragraph.")]);
    const paragraphs = [...page.root.querySelectorAll(".message-body p")];
    assert.equal(paragraphs.length, 2);
    assert.equal(paragraphs[0], first, "the first paragraph was redrawn");
    assert.equal(paragraphs[1]?.textContent, "Second paragraph.");
});

test("a session sent again replaces the old one with nothing in between", () => {
    // Arrange
    const page = openTranscript();
    page.events([agentText("m1", "The old one.")]);

    // Act
    page.receive({ type: "clear", hold: true });
    const afterClear = page.text();
    page.receive({ type: "events", messages: [agentText("m2", "The new one, ")], hold: true });
    const whileHeld = page.text();
    page.events([agentText("m2", "whole.")]);

    // Assert
    assert.match(afterClear, /The old one\./);
    assert.match(whileHeld, /The old one\./);
    assert.match(page.text(), /The new one, whole\./);
    assert.doesNotMatch(page.text(), /The old one\./);
});

describe("a session in pieces", () => {
    const tool = (toolCallId: string, fields: Record<string, unknown>) =>
        update({ sessionUpdate: "tool_call_update", toolCallId, ...fields });
    const toolStart = (toolCallId: string, title: string) =>
        update({ sessionUpdate: "tool_call", toolCallId, title, kind: "execute", status: "pending" });
    const userText = (messageId: string, text: string) =>
        update({ sessionUpdate: "user_message_chunk", messageId, content: { type: "text", text } });
    const plan = (content: string) => update({ sessionUpdate: "plan", entries: [{ content, status: "pending", priority: "medium" }] });

    function openAtEnd(messages: Notification[]) {
        const page = openTranscript();
        page.receive({ type: "clear", more: true });
        page.events(messages);
        return {
            ...page,
            earlier(earlier: Notification[], more: boolean, before = "newest") {
                page.receive({ type: "earlier", messages: earlier, before, more });
            },
            loadingRows: () => [...page.root.querySelectorAll(".item-loading")].map((row) => row.textContent),
            titles: () => [...page.root.querySelectorAll(".tool-title")].map((title) => title.textContent),
        };
    }

    test("earlier pieces go in above, under a loading row until the first", () => {
        const page = openAtEnd([agentText("m3", "Third.")]);
        assert.deepEqual(page.loadingRows(), ["Loading earlier messages…"]);

        page.earlier([agentText("m2", "Second.")], true);
        assert.match(page.text(), /Loading earlier.*Second\..*Third\./);

        page.earlier([agentText("m1", "First.")], false);
        assert.match(page.text(), /First\..*Second\..*Third\./);
        assert.deepEqual(page.loadingRows(), []);
    });

    test("an earlier piece can come in several messages", () => {
        const page = openAtEnd([agentText("m3", "Third.")]);
        page.receive({ type: "earlier", messages: [agentText("m1", "First.")], before: "newest", more: false, hold: true });
        assert.doesNotMatch(page.text(), /First/);
        page.earlier([agentText("m2", "Second.")], false);
        assert.match(page.text(), /First\..*Second\..*Third\./);
    });

    test("a tool call's update waits out of sight for its start, through more than one piece", () => {
        const page = openAtEnd([
            agentText("m3", "Third."),
            tool("t1", { status: "completed", content: [{ type: "content", content: { type: "text", text: "The output." } }] }),
        ]);
        assert.deepEqual(page.titles(), []);

        page.earlier([tool("t1", { status: "in_progress" }), agentText("m2", "Second.")], true);
        assert.deepEqual(page.titles(), []);

        page.earlier([toolStart("t1", "Run the tests"), agentText("m1", "First.")], false);
        assert.deepEqual(page.titles(), ["Run the tests"]);
        assert.match(page.text(), /Run the tests.*Done.*The output\..*First\..*Second\..*Third\./);

        page.events([tool("t1", { title: "Ran the tests" })]);
        assert.deepEqual(page.titles(), ["Ran the tests"]);
    });

    test("an update whose start the session never had shows where it came, once everything loaded", () => {
        const page = openAtEnd([tool("t1", { title: "Carry on" }), agentText("m2", "Second.")]);
        page.earlier([agentText("m1", "First.")], false);
        assert.match(page.text(), /First\..*Carry on.*Second\./);
    });

    test("an answer to a request that hasn't loaded shows with the request", () => {
        const resolved = {
            method: "permission/resolved",
            params: { permissionId: "p1", outcome: { outcome: "selected", optionId: "allow" }, answeredBy: { name: "Studio" } },
        };
        const requested = {
            method: "permission/requested",
            params: {
                permissionId: "p1",
                request: { toolCall: { title: "Run make" }, options: [{ optionId: "allow", name: "Allow", kind: "allow_once" }] },
            },
        };
        const page = openAtEnd([resolved, agentText("m2", "Second.")]);
        assert.equal(page.root.querySelectorAll(".item-permission").length, 0);
        page.earlier([requested], false);
        assert.equal(page.root.querySelectorAll(".item-permission").length, 1);
        assert.match(page.text(), /Run make.*Studio.*Second\./);

        const without = openAtEnd([resolved]);
        without.earlier([agentText("m1", "First.")], false);
        assert.equal(without.root.querySelectorAll(".item-permission").length, 0);
    });

    test("a plan, a subagent, and a compaction seen in both pieces are each one item", () => {
        const subagent = (fields: Record<string, unknown>) => update({ sessionUpdate: "subagent_update", sessionId: "s1", ...fields });
        const compaction = (status: string) => update({ sessionUpdate: "compaction_update", compactionId: "c1", status });
        const page = openAtEnd([plan("Newer step"), subagent({ state: "done" }), compaction("completed"), userText("u2", "Next.")]);
        page.earlier(
            [userText("u1", "Go."), plan("Older step"), subagent({ title: "Reviewer", state: "running" }), compaction("in_progress")],
            false,
        );
        for (const kind of ["plan", "subagent", "compaction"]) {
            assert.equal(page.root.querySelectorAll(`.item-${kind}`).length, 1, kind);
        }
        assert.match(page.text(), /Go\..*Newer step.*“Reviewer” done.*Next\./);
        assert.doesNotMatch(page.text(), /Older step/);
    });

    test("a plan from another turn stays its own", () => {
        const page = openAtEnd([userText("u2", "Next."), plan("Second turn")]);
        page.earlier([userText("u1", "Go."), plan("First turn")], false);
        assert.equal(page.root.querySelectorAll(".item-plan").length, 2);
    });

    test("reopening after a subagent adds only what's news, whole and cut anywhere", async () => {
        // Arrange
        const fixture = JSON.parse(await readFile("../Protocol/fixtures/24-reopening-after-a-subagent.json", "utf8")) as {
            exchange: { message: { method?: string; params?: Record<string, unknown> } }[];
        };
        const all = fixture.exchange.flatMap(({ message }) =>
            message.method === "session/event" ? [{ method: message.method, params: message.params }] : [],
        );
        const notes = (page: ReturnType<typeof openTranscript>) =>
            [...page.root.querySelectorAll(".item-note, .item-subagent")].map((note) =>
                (note.textContent ?? "").replace(/\s+/g, " ").trim(),
            );
        const expected = [
            /^Subagent “Find the store” completed/,
            /^Subagent “Find the store” model: Haiku 5\.5/,
            /^Subagent “Find the reader” running/,
            /^Subagent “Find the reader” model: Haiku 5\.5/,
            /^Subagent “Find the reader” model: Opus 5\.6/,
            /^Title set to “Where notes are kept”/,
        ];
        const showsAll = (page: ReturnType<typeof openTranscript>, when: string) => {
            const shown = notes(page);
            assert.equal(shown.length, expected.length, `${when}: ${shown.join(" | ")}`);
            for (const [index, pattern] of expected.entries()) {
                assert.match(shown[index] ?? "", pattern, when);
            }
        };

        // Act and assert
        const whole = openTranscript();
        whole.receive({ type: "clear", title: "Add a README" });
        whole.events(all);
        showsAll(whole, "whole");
        for (let cut = 1; cut < all.length; cut++) {
            const page = openTranscript();
            page.receive({ type: "clear", more: true, title: "Add a README" });
            for (const event of all.slice(cut)) {
                page.events([event]);
            }
            for (const note of notes(page)) {
                assert.ok(
                    expected.some((pattern) => pattern.test(note)),
                    `cut at ${cut}, before the rest loads: ${note}`,
                );
            }
            const middle = Math.floor(cut / 2);
            page.receive({ type: "earlier", messages: all.slice(middle, cut), before: "newest", more: true });
            page.receive({ type: "earlier", messages: all.slice(0, middle), before: "newest", more: false });
            showsAll(page, `cut at ${cut}`);
        }
    });

    test("a form asked by a tool call in an earlier piece stays the tool call's record", () => {
        const form = {
            method: "form/requested",
            params: { formId: "f1", request: { toolCallId: "t1", mode: "form", message: "Which?", requestedSchema: { properties: {} } } },
        };
        const page = openAtEnd([form, agentText("m1", "Waiting.")]);
        page.earlier(
            [
                update({
                    sessionUpdate: "tool_call",
                    toolCallId: "t1",
                    title: "AskUserQuestion",
                    _meta: { claudeCode: { toolName: "AskUserQuestion" } },
                    rawInput: { questions: [{ question: "Which?", header: "Which", options: [{ label: "A" }] }] },
                }),
            ],
            false,
        );
        const drawn = [...page.root.querySelectorAll<HTMLElement>(".item-form")].filter((item) => !item.hidden);
        assert.equal(drawn.length, 0);
    });

    test("a message cut between pieces is whole again, and goes on streaming", () => {
        const page = openAtEnd([agentText("m1", "second half")]);
        page.earlier([agentText("m1", "First half, ")], false);
        page.events([agentText("m1", ", and more")]);
        assert.equal(page.root.querySelectorAll(".item-message").length, 1);
        assert.match(page.text(), /First half, second half, and more/);
    });

    test("a part jumped to shows above a gap, which closes once what's between has loaded", () => {
        // Arrange
        const page = openAtEnd([agentText("m9", "Ninth.")]);

        // Act and assert
        page.receive({ type: "part", messages: [agentText("m3", "Third.")], more: true, gap: true, messageId: "m3" });
        assert.deepEqual(page.loadingRows(), ["Loading earlier messages…", "Loading messages…"]);
        assert.match(page.text(), /Third\..*Loading messages.*Ninth\./);

        page.earlier([agentText("m2", "Second.")], true, "jumpedTo");
        page.earlier([agentText("m8", "Eighth.")], true);
        assert.match(page.text(), /Second\..*Third\..*Loading messages.*Eighth\..*Ninth\./);

        page.earlier([agentText("m4", "Fourth.")], false);
        assert.deepEqual(page.loadingRows(), ["Loading earlier messages…"]);
        assert.match(page.text(), /Third\..*Fourth\..*Eighth\./);

        page.earlier([agentText("m1", "First.")], false);
        assert.deepEqual(page.loadingRows(), []);
    });

    test("another jump drops the part from the one before, and one that reaches the end leaves no gap", () => {
        const page = openAtEnd([agentText("m9", "Ninth.")]);
        page.receive({ type: "part", messages: [agentText("m3", "Third.")], more: true, gap: true, messageId: "m3" });
        page.receive({ type: "part", messages: [agentText("m8", "Eighth.")], more: true, gap: false, messageId: "m8" });
        assert.doesNotMatch(page.text(), /Third/);
        assert.deepEqual(page.loadingRows(), ["Loading earlier messages…"]);
    });

    test("the app hears which loading row is near the screen", () => {
        const page = openAtEnd([agentText("m2", "Second.")]);
        page.earlier([agentText("m1", "First.")], false);
        assert.deepEqual(
            page.sent("loadingNear").map((message) => message.place),
            ["top", null],
        );
    });
});

describe("images left out of the session", () => {
    const leftOut = { imageId: "s7:4:0", size: 70, width: 400, height: 200 };
    // New each time, since the page keeps the image's bytes in the block.
    const withImage = () =>
        update({
            sessionUpdate: "agent_message_chunk",
            messageId: "m",
            content: { type: "image", mimeType: "image/png", data: "", _meta: { trestle: leftOut } },
        });

    // happy-dom does no layout, so the test says what's near the screen.
    function openWithObserver() {
        let report: ((entries: unknown[]) => void) | undefined;
        const page = openTranscript((window) => {
            (window as unknown as { IntersectionObserver: unknown }).IntersectionObserver = class {
                constructor(callback: (entries: unknown[]) => void) {
                    report = callback;
                }
                observe(): void {}
                unobserve(): void {}
                disconnect(): void {}
            };
        });
        page.events([withImage()]);
        const box = page.root.querySelector<HTMLElement>(".left-out-image");
        assert.ok(box);
        const near = async (isIntersecting: boolean) => {
            report?.([{ target: box, isIntersecting }]);
            await new Promise((resolve) => setTimeout(resolve, 100));
        };
        return { ...page, box, near };
    }

    test("keep a box their size, and ask for nothing until they're near the screen", async () => {
        const page = openWithObserver();
        assert.equal(page.box.style.aspectRatio, "400 / 200");
        assert.deepEqual(page.sent("imagesNear"), []);

        await page.near(true);
        await page.near(false);
        assert.deepEqual(
            page.sent("imagesNear").map((message) => message.imageIds),
            [["s7:4:0"], []],
        );
    });

    test("are drawn from the bytes the app passes in, and open larger from them", async () => {
        const page = openWithObserver();
        await page.near(true);
        page.receive({ type: "sessionImage", imageId: "s7:4:0", data: samplePNG() });

        const image = page.root.querySelector("img");
        assert.ok(image?.src.startsWith("blob:"));
        assert.equal(page.root.querySelector(".left-out-image"), null);
        page.click(image);
        assert.equal(page.sent("previewImage")[0]?.data, samplePNG());
    });

    test("say so when the runner no longer has them", async () => {
        const page = openWithObserver();
        page.receive({ type: "sessionImageFailed", imageId: "s7:4:0" });
        assert.match(page.text(), /isn't available anymore/);
    });

    test("of a type that isn't drawn stay undrawn", () => {
        const page = openWithObserver();
        page.events([
            update({
                sessionUpdate: "agent_message_chunk",
                messageId: "svg",
                content: { type: "image", mimeType: "image/svg+xml", data: "", _meta: { trestle: { imageId: "s7:5:0", size: 9 } } },
            }),
        ]);
        page.receive({ type: "sessionImage", imageId: "s7:5:0", data: "PHN2Zy8+" });
        assert.equal(page.root.querySelectorAll("img").length, 0);
    });
});

test("copying a message sends its text to the app", () => {
    const page = openTranscript();
    page.events([agentText("m", "I added `--version`, "), agentText("m", "and the tests pass.")]);
    page.click(page.root.querySelector(".item-message .copy-button"));
    assert.deepEqual(page.sent("copy"), [{ type: "copy", text: "I added `--version`, and the tests pass." }]);
});

test("background task updates aren't drawn, since the app shows them above the composer", () => {
    // Arrange
    const page = openTranscript();

    // Act
    page.events([
        update({ sessionUpdate: "async_task_spawned", asyncTaskId: "t1", name: "Run the tests", taskType: "shell" }),
        update({ sessionUpdate: "async_task_progress", asyncTaskId: "t1", outputFilePath: "/tmp/t1.output" }),
        update({ sessionUpdate: "async_task_state_update", asyncTaskId: "t1", state: "completed" }),
        agentText("m", "Done."),
    ]);

    // Assert
    assert.equal(page.root.querySelectorAll(".item").length, 1);
    assert.doesNotMatch(page.text(), /Run the tests|async_task/);
});

test("each paragraph and list copies its own Markdown source", () => {
    // Arrange
    const page = openTranscript();
    page.events([agentText("m", "First, **bold** text.\n\n- one\n- `two`\n\n```sh\nls\n```\n")]);
    const blocks = [...page.root.querySelectorAll(".markdown-block")];

    // Act
    for (const block of blocks) {
        page.click(block.querySelector(":scope > .copy-button"));
    }

    // Assert
    assert.equal(blocks.length, 2, "the code block has its own copy button, not a block's");
    assert.deepEqual(
        page.sent("copy").map((message) => message.text),
        ["First, **bold** text.", "- one\n- `two`"],
    );
});

test("a streaming reply keeps each finished block's copy button", () => {
    // Arrange
    const page = openTranscript();
    page.events([agentText("m", "Done.\n\nNext")]);
    const first = page.root.querySelector(".markdown-block");

    // Act
    page.events([agentText("m", " step.")]);

    // Assert
    assert.equal(page.root.querySelector(".markdown-block"), first);
    page.click(page.root.querySelectorAll(".markdown-block")[1]?.querySelector(".copy-button"));
    assert.deepEqual(page.sent("copy"), [{ type: "copy", text: "Next step." }]);
});

test("code blocks wrap from the setting, and each one's toggle flips it", () => {
    // Arrange
    const page = openTranscript();
    page.events([agentText("m", "```\na\n```\n\n```\nb\n```\n")]);
    const [first, second] = [...page.root.querySelectorAll(".code-block")];
    assert.ok(first && second);
    const unwrappedAtFirst = !first.classList.contains("wrapped");

    // Act
    page.click(first.querySelector(".wrap-button"));
    const toggled = first.classList.contains("wrapped") && !second.classList.contains("wrapped");
    page.receive({ type: "appearance", properties: {}, wrapsCode: true });

    // Assert
    assert.ok(unwrappedAtFirst);
    assert.ok(toggled);
    assert.ok(first.classList.contains("wrapped") && second.classList.contains("wrapped"));
    assert.equal(first.querySelector(".wrap-button")?.getAttribute("aria-pressed"), "true");
});

test("appearance sets only custom properties and a known color scheme", () => {
    const page = openTranscript();
    const style = page.document.documentElement.style;
    page.receive({
        type: "appearance",
        colorScheme: "dark",
        properties: { "--text": "rgb(1, 2, 3)", "background-image": "url(https://attacker.example/x.png)" },
    });
    assert.equal(style.getPropertyValue("--text"), "rgb(1, 2, 3)");
    assert.equal(style.getPropertyValue("background-image"), "");
    assert.equal(page.document.documentElement.dataset.scheme, "dark");

    page.receive({ type: "appearance", colorScheme: "sepia" });
    assert.equal(page.document.documentElement.dataset.scheme, "dark");
});

test("the page loads only its own files, with no inline script", () => {
    const policy = /http-equiv="Content-Security-Policy" content="([^"]*)"/.exec(html)?.[1];
    assert.equal(policy, "default-src 'self'; img-src blob:");
    const scripts = [...html.matchAll(/<script([^>]*)>([\s\S]*?)<\/script>/g)];
    assert.deepEqual(
        scripts.map((script) => [script[1]?.includes('src="transcript.js"'), script[2]]),
        [[true, ""]],
    );
});

describe("following the end", () => {
    // happy-dom does no layout, so the test says how tall things are, and when they changed.
    function openWithLayout({ touch: touchScreen = false } = {}) {
        const size = { item: 100, viewport: 300 };
        const resized = new Map<string, () => void>();
        const page = openTranscript((window) => {
            (window as unknown as { matchMedia: unknown }).matchMedia = () => ({ matches: touchScreen });
            (window as unknown as { ResizeObserver: unknown }).ResizeObserver = class {
                private readonly callback: () => void;
                constructor(callback: () => void) {
                    this.callback = callback;
                }
                observe(element: { id: string; className: string }): void {
                    resized.set(element.id || element.className, this.callback);
                }
            };
        });
        const { root, window } = page;
        const items = () => root.querySelectorAll("article").length;
        Object.defineProperty(root, "clientHeight", { get: () => size.viewport });
        Object.defineProperty(root, "scrollHeight", { get: () => items() * size.item });
        window.HTMLElement.prototype.getBoundingClientRect = function (this: HTMLElement) {
            const height = this.tagName === "ARTICLE" ? size.item : this.className === "items" ? items() * size.item : 0;
            return new window.DOMRect(0, 0, 600, height);
        } as never;
        const say = (text: string) => ({
            method: "session/event",
            params: {
                update: { sessionUpdate: "user_message_chunk", messageId: text, content: { type: "text", text } },
            },
        });
        page.events(["one", "two", "three", "four", "five"].map(say));
        const end = () => root.scrollHeight - root.clientHeight;
        const scrollTo = (top: number) => {
            root.scrollTop = top;
            root.dispatchEvent(new window.Event("scroll"));
        };
        // What was drawn changed height, and the page gets to its next frame, with nothing from the app.
        const contentResized = async () => {
            resized.get("items")?.();
            await new Promise((resolve) => window.requestAnimationFrame(() => resolve(undefined)));
        };
        const viewResized = () => resized.get("transcript")?.();
        const touch = (kind: "touchstart" | "touchend") => root.dispatchEvent(new window.Event(kind));
        // Long enough without a scroll event for the list to count as at rest, and to draw again.
        const settled = () => new Promise((resolve) => setTimeout(resolve, 250));
        return { ...page, size, say, end, scrollTo, contentResized, viewResized, touch, settled };
    }

    test("an image that loads late keeps the end in view", async () => {
        const page = openWithLayout();
        assert.equal(page.root.scrollTop, page.end());

        page.size.item = 180;
        await page.contentResized();

        assert.equal(page.root.scrollTop, page.end());
    });

    test("the composer coming up just after a jump doesn't take the list back to the end", async () => {
        const page = openWithLayout();
        assert.equal(page.root.scrollTop, page.end());

        page.window.trestle.receive({ type: "scrollTo", messageId: "two" });
        page.size.viewport = 250;
        page.viewResized();
        await page.settled();

        assert.equal(page.root.scrollTop, 100);
    });

    test("the keyboard going away isn't taken for scrolling up", () => {
        const page = openWithLayout();

        // The view grows, which moves the position up, and an image loads before the scroll event.
        page.size.viewport = 420;
        page.size.item = 104;
        page.scrollTo(80);
        page.events([page.say("six")]);

        assert.equal(page.root.scrollTop, page.end());
    });

    test("the composer opening on a touch screen isn't taken for scrolling up", () => {
        const page = openWithLayout({ touch: true });

        // The list shrank and grew again before the scroll event for it, so only its position shows it.
        page.size.item = 120;
        page.scrollTo(80);
        page.events([page.say("six")]);

        assert.equal(page.root.scrollTop, page.end());
    });

    test("a flick up on a touch screen lets go of the end", () => {
        const page = openWithLayout({ touch: true });

        page.root.dispatchEvent(new page.window.Event("touchstart"));
        page.root.dispatchEvent(new page.window.Event("touchend"));
        page.scrollTo(120);
        page.events([page.say("six")]);

        assert.equal(page.root.scrollTop, 120);
    });

    test("scrolling up stays where it was left while a reply streams", () => {
        const page = openWithLayout();

        page.scrollTo(40);
        page.events([page.say("six")]);

        assert.equal(page.root.scrollTop, 40);
    });

    test("sending follows the end again after scrolling up", () => {
        const page = openWithLayout();
        page.scrollTo(40);

        page.receive({ type: "scroll", to: "end" });
        page.events([page.say("six")]);

        assert.equal(page.root.scrollTop, page.end());
    });

    test("a piece going in above holds the line being read, and waits for a glide to end", async () => {
        // Arrange
        const page = openWithLayout({ touch: true });
        page.touch("touchstart");
        page.scrollTo(100);
        page.touch("touchend");
        page.scrollTo(90);

        // Act
        page.receive({ type: "earlier", messages: ["a", "b", "c"].map(page.say), before: "newest", more: false });
        const whileGliding = page.root.querySelectorAll("article").length;
        const topWhileGliding = page.root.scrollTop;
        await page.settled();

        // Assert
        assert.equal(whileGliding, 5);
        assert.equal(topWhileGliding, 90);
        assert.equal(page.root.querySelectorAll("article").length, 8);
        assert.equal(page.root.scrollTop, 390);
    });

    test("a piece going in above keeps the end in view", () => {
        const page = openWithLayout();
        page.receive({ type: "earlier", messages: ["a", "b", "c"].map(page.say), before: "newest", more: true });
        assert.equal(page.root.scrollTop, page.end());
    });

    test("a piece that takes the loading row's place at the top holds the first message", () => {
        const page = openWithLayout();
        page.receive({ type: "clear", more: true });
        page.events(["one", "two", "three", "four", "five"].map(page.say));
        page.scrollTo(0);
        page.receive({ type: "earlier", messages: ["a", "b"].map(page.say), before: "newest", more: false });
        // The first message was 100 px down, under the loading row, and is now below two others.
        assert.equal(page.root.scrollTop, 100);
    });

    // Lines of two heights, laid out as a browser does: what's drawn between the two spacers.
    async function glideThroughLines() {
        const page = openTranscript((window) => {
            (window as unknown as { matchMedia: unknown }).matchMedia = () => ({ matches: true });
        });
        const { root, window } = page;
        const heightOf = (element: Element) => (element.classList.contains("item-message") ? 130 : 40);
        const spacer = (end: "first" | "last") =>
            Number.parseFloat(
                (end === "first" ? root.firstElementChild : root.lastElementChild)?.getAttribute("style")?.match(/([\d.]+)px/)?.[1] ?? "0",
            );
        const drawn = () => [...root.querySelectorAll("article")];
        const contentHeight = () => drawn().reduce((sum, article) => sum + heightOf(article), 0);
        Object.defineProperty(root, "clientHeight", { get: () => 600 });
        Object.defineProperty(root, "scrollHeight", { get: () => spacer("first") + contentHeight() + spacer("last") });
        window.HTMLElement.prototype.getBoundingClientRect = function (this: HTMLElement) {
            return new window.DOMRect(0, 0, 600, this.tagName === "ARTICLE" ? heightOf(this) : contentHeight());
        } as never;
        page.events(
            Array.from({ length: 400 }, (_, index) =>
                index % 10 === 0
                    ? agentText(`m${index}`, `Message ${index}.`)
                    : update({ sessionUpdate: "tool_call", toolCallId: `t${index}`, title: `Step ${index}.`, status: "completed" }),
            ),
        );
        // Where each drawn line is on the screen.
        const places = () => {
            let top = spacer("first") - root.scrollTop;
            return new Map(
                drawn().map((article) => {
                    const place: [string, number] = [/(Message|Step) \d+\./.exec(article.textContent ?? "")?.[0] ?? "", top];
                    top += heightOf(article);
                    return place;
                }),
            );
        };
        const nextFrame = () => new Promise((resolve) => window.requestAnimationFrame(() => resolve(undefined)));
        return { ...page, places, spacer, nextFrame };
    }

    test("lines drawn at another height than guessed don't move the ones on screen during a glide, or once it ends", async () => {
        // Arrange
        const page = await glideThroughLines();
        const { root, window } = page;
        const worstMove = { while: 0, after: 0 };
        const compare = (before: Map<string, number>, after: Map<string, number>, by: number) =>
            Math.max(
                ...[...before]
                    .filter(([name, top]) => after.has(name) && top > -100 && top < 600)
                    .map(([name, top]) => Math.abs((after.get(name) ?? 0) - top - by)),
            );

        // Act
        root.dispatchEvent(new window.Event("touchstart"));
        root.dispatchEvent(new window.Event("touchend"));
        for (let step = 0; step < 60; step++) {
            const before = page.places();
            const position = root.scrollTop - 90;
            root.scrollTop = position;
            root.dispatchEvent(new window.Event("scroll"));
            await page.nextFrame();
            assert.equal(root.scrollTop, position, "the list set the position during the glide");
            worstMove.while = Math.max(worstMove.while, compare(before, page.places(), 90));
        }
        const gliding = page.places();
        await new Promise((resolve) => setTimeout(resolve, 250));
        await page.nextFrame();
        worstMove.after = compare(gliding, page.places(), 0);

        // Assert
        assert.ok(worstMove.while < 1, `a line jumped ${worstMove.while} px during the glide`);
        assert.ok(worstMove.after < 1, `a line jumped ${worstMove.after} px once the list was at rest`);
    });

    test("the first line is at the top after gliding all the way up", async () => {
        const page = await glideThroughLines();
        const { root, window } = page;
        root.dispatchEvent(new window.Event("touchstart"));
        root.dispatchEvent(new window.Event("touchend"));
        while (root.scrollTop > 0) {
            root.scrollTop = Math.max(0, root.scrollTop - 250);
            root.dispatchEvent(new window.Event("scroll"));
            await page.nextFrame();
        }
        await new Promise((resolve) => setTimeout(resolve, 250));
        await page.nextFrame();
        assert.equal(root.scrollTop, 0);
        assert.equal(page.spacer("first"), 0);
        assert.equal(page.places().get("Message 0."), 0);
    });

    test("a bounce past the end is left to finish", () => {
        const page = openWithLayout({ touch: true });
        const end = page.end();

        page.touch("touchstart");
        page.scrollTo(end + 60);
        page.window.trestle.flush();
        assert.equal(page.root.scrollTop, end + 60);

        page.touch("touchend");
        page.scrollTo(end + 40);
        page.window.trestle.flush();
        assert.equal(page.root.scrollTop, end + 40);
    });

    test("a bounce past the top is left to finish", () => {
        const page = openWithLayout({ touch: true });

        page.touch("touchstart");
        page.scrollTo(-60);
        page.window.trestle.flush();
        assert.equal(page.root.scrollTop, -60);

        page.touch("touchend");
        page.scrollTo(-40);
        page.events([page.say("six")]);
        assert.equal(page.root.scrollTop, -40);
    });

    test("a reply streaming into a bounce shows at once, and is followed once the bounce is over", async () => {
        const page = openWithLayout({ touch: true });
        const end = page.end();
        page.touch("touchstart");
        page.scrollTo(end + 60);
        page.touch("touchend");
        page.scrollTo(end + 40);

        page.events([page.say("six")]);
        assert.ok(page.text().includes("six"));
        assert.equal(page.root.scrollTop, end + 40);

        page.scrollTo(end + 10);
        page.events([page.say("seven")]);
        assert.equal(page.root.scrollTop, end + 10);

        await page.settled();
        assert.equal(page.root.scrollTop, page.end());
        assert.ok(page.sent("scrolled").every((message) => message.atEnd));
    });

    test("a flick up just after a bounce lets go of the end", async () => {
        const page = openWithLayout({ touch: true });
        const end = page.end();
        page.touch("touchstart");
        page.scrollTo(end + 60);
        page.touch("touchend");
        page.scrollTo(end);

        page.touch("touchstart");
        page.touch("touchend");
        page.scrollTo(end - 80);
        page.events([page.say("six")]);
        await page.settled();

        assert.equal(page.root.scrollTop, end - 80);
    });

    test("a glide that stops just short of the end stays there until there's more to show", async () => {
        const page = openWithLayout({ touch: true });
        const short = page.end() - 10;
        page.touch("touchstart");
        page.scrollTo(page.end() - 100);
        page.touch("touchend");
        page.scrollTo(short);

        await page.settled();
        assert.equal(page.root.scrollTop, short);

        page.events([page.say("six")]);
        assert.equal(page.root.scrollTop, page.end());
    });

    test("jumping to the end doesn't wait for a glide to finish", () => {
        const page = openWithLayout({ touch: true });
        page.touch("touchstart");
        page.scrollTo(100);
        page.touch("touchend");
        page.scrollTo(80);

        page.receive({ type: "scroll", to: "end" });

        assert.equal(page.root.scrollTop, page.end());
    });
});
