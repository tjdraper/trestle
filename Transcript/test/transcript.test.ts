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

test("a session drawn end first is swapped for the whole of it with nothing in between", () => {
    // Arrange
    const page = openTranscript();
    page.events([agentText("m2", "The end.")]);

    // Act
    page.receive({ type: "clear", deferred: true });
    const afterClear = page.text();
    page.receive({ type: "events", messages: [agentText("m1", "The start.")], hold: true });
    const whileHeld = page.text();
    page.receive({ type: "events", messages: [agentText("m2", "The end.")] });

    // Assert
    assert.match(afterClear, /The end\./);
    assert.doesNotMatch(afterClear, /The start\./);
    assert.match(whileHeld, /The end\./);
    assert.doesNotMatch(whileHeld, /The start\./);
    assert.match(page.text(), /The start\..*The end\./);
    assert.equal(page.root.querySelectorAll(".item-message").length, 2);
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
        const touch = (kind: "touchstart" | "touchend") => root.dispatchEvent(new window.Event(kind));
        // Long enough without a scroll event for the list to count as at rest, and to draw again.
        const settled = () => new Promise((resolve) => setTimeout(resolve, 250));
        return { ...page, size, say, end, scrollTo, contentResized, touch, settled };
    }

    test("an image that loads late keeps the end in view", async () => {
        const page = openWithLayout();
        assert.equal(page.root.scrollTop, page.end());

        page.size.item = 180;
        await page.contentResized();

        assert.equal(page.root.scrollTop, page.end());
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
