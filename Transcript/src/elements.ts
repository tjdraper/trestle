import { structuredPatch } from "diff";
import { copyButton } from "./copy.ts";
import { h } from "./dom.ts";
import { languageForPath } from "./highlight.ts";
import { acpImage } from "./images.ts";
import { asArray, asNumber, asRecord, asString, type JsonRecord, prettyJson } from "./json.ts";
import { codeBlock, renderMarkdown, StreamingMarkdown } from "./markdown.ts";
import { formatBytes, type Item, type ItemOf, type Part } from "./session.ts";

// One drawn item. A view updates its element in place when its item changes, so a streaming reply
// keeps the blocks it already drew.
export interface ItemView {
    readonly element: HTMLElement;
    update(): void;
}

export function createView(item: Item): ItemView {
    const element = h("article", `item item-${item.kind}`);
    if (item.subagent) {
        element.classList.add("subagent-item");
    }
    if (item.kind === "message") {
        return new MessageView(item, element);
    }
    const draw = () => {
        element.replaceChildren(...drawItem(item));
    };
    draw();
    return { element, update: draw };
}

function drawItem(item: Item): Node[] {
    switch (item.kind) {
        case "message":
            return [];
        case "tool":
            return drawTool(item);
        case "plan":
            return drawPlan(item);
        case "usage":
            return drawUsage(item);
        case "note":
            return [h("div", `note note-${item.tone}`, item.text)];
        case "compaction":
            return drawCompaction(item);
        case "subagent":
            return [h("div", "note note-info", `Subagent ${item.title ? `“${item.title}” ` : ""}${item.state ?? "started"}`)];
        case "permission":
            return drawPermission(item);
        case "form":
            return drawForm(item);
        case "unknown":
            return [unknownElement(item.label, item.value)];
    }
}

function header(title: Node | string, copyText: (() => string) | undefined, ...extra: (Node | string)[]): HTMLElement {
    return h("header", "item-header", h("span", "item-title", title), ...extra, copyText ? copyButton("Copy", copyText) : undefined);
}

// The plain element for content this version doesn't know: its kind and its JSON (§5 of the plan).
export function unknownElement(kind: string, value: unknown): HTMLElement {
    const json = prettyJson(value);
    return h(
        "div",
        "unknown",
        header(h("span", undefined, "Unknown content: ", h("code", "inline-code", kind)), () => json),
        codeBlock(json, "json"),
    );
}

function partsText(parts: Part[]): string {
    return parts
        .map((part) => (part.type === "text" ? part.text : blockText(part.block)))
        .filter((text) => text.length > 0)
        .join("\n\n");
}

function blockText(block: JsonRecord): string {
    switch (block.type) {
        case "text":
            return asString(block.text) ?? "";
        case "resource_link":
            return asString(block.uri) ?? "";
        case "resource":
            return asString(asRecord(block.resource)?.text) ?? "";
        default:
            return "";
    }
}

export function contentBlock(block: JsonRecord): HTMLElement {
    switch (block.type) {
        case "text":
            return h("div", "markdown", renderMarkdown(asString(block.text) ?? ""));
        case "image": {
            const data = asString(block.data);
            if (data) {
                return acpImage(block, data, asString(block.mimeType) ?? "");
            }
            const uri = asString(block.uri);
            return h("div", "image-unavailable", uri ? `Image at ${uri}` : "An image with no data");
        }
        case "resource_link": {
            const uri = asString(block.uri) ?? "";
            const size = asNumber(block.size);
            const details = [asString(block.mimeType), size === undefined ? undefined : formatBytes(size)].filter(Boolean).join(", ");
            const name = asString(block.title) ?? asString(block.name) ?? uri;
            return h(
                "div",
                "resource",
                h("span", "resource-name", name),
                details ? h("span", "resource-details", details) : undefined,
                h("div", "resource-uri", uri),
            );
        }
        case "resource": {
            const resource = asRecord(block.resource) ?? {};
            const uri = asString(resource.uri) ?? "";
            const text = asString(resource.text);
            if (text !== undefined) {
                return codeBlock(text, languageForPath(uri), uri.split("/").pop() || uri);
            }
            return h(
                "div",
                "resource",
                h("span", "resource-name", uri.split("/").pop() || uri),
                h("span", "resource-details", asString(resource.mimeType) ?? "file"),
            );
        }
        case "audio":
            return h(
                "div",
                "resource",
                h("span", "resource-name", "Audio clip"),
                h("span", "resource-details", asString(block.mimeType) ?? ""),
            );
        default:
            return unknownElement(asString(block.type) ?? "content", block);
    }
}

const roleLabels = { user: "You", agent: "Agent", thought: "Thinking" } as const;

class MessageView implements ItemView {
    private views: { part: Part; markdown?: StreamingMarkdown; element: HTMLElement }[] = [];
    private body = h("div", "message-body");
    private item: ItemOf<"message">;
    readonly element: HTMLElement;

    constructor(item: ItemOf<"message">, element: HTMLElement) {
        this.item = item;
        this.element = element;
        element.classList.add(`message-${item.role}`);
        const copy = copyButton("Copy message", () => partsText(this.item.parts));
        const label = this.item.subagent ? `${roleLabels[item.role]} (subagent)` : roleLabels[item.role];
        if (item.role === "thought") {
            const details = h("details", "thought", h("summary", undefined, h("span", "item-title", label), copy), this.body);
            element.append(details);
        } else {
            element.append(
                header(label, () => partsText(this.item.parts)),
                this.body,
            );
        }
        this.update();
    }

    update(): void {
        const parts = this.item.parts;
        // Parts only grow, and only the last text part grows, so earlier views stay as they are.
        for (let index = 0; index < parts.length; index++) {
            const part = parts[index];
            if (!part) {
                continue;
            }
            const view = this.views[index];
            if (view && view.part === part && part.type !== "text") {
                continue;
            }
            if (part.type === "text") {
                if (view?.markdown) {
                    view.markdown.update(part.text);
                    continue;
                }
                const markdown = new StreamingMarkdown();
                markdown.update(part.text);
                this.views[index] = { part, markdown, element: markdown.element };
                this.body.append(markdown.element);
            } else {
                const element = contentBlock(part.block);
                this.views[index] = { part, element };
                this.body.append(element);
            }
        }
    }
}

const statusLabels: Record<string, string> = { pending: "Pending", in_progress: "Running", completed: "Done", failed: "Failed" };
const kindLabels: Record<string, string> = {
    read: "Read",
    edit: "Edit",
    delete: "Delete",
    move: "Move",
    search: "Search",
    execute: "Run",
    think: "Think",
    fetch: "Fetch",
    switch_mode: "Mode",
    other: "Tool",
};

function toolText(item: ItemOf<"tool">): string {
    const lines = [item.title];
    for (const entry of item.content) {
        const content = asRecord(entry);
        if (content?.type === "content") {
            lines.push(blockText(asRecord(content.content) ?? {}));
        } else if (content?.type === "diff") {
            lines.push(diffText(content));
        }
    }
    return lines.filter(Boolean).join("\n\n");
}

function drawTool(item: ItemOf<"tool">): Node[] {
    const status = h("span", `tool-status status-${item.status}`, statusLabels[item.status] ?? item.status);
    // Claude's titles often start with the kind already, as "Edit main.go" does.
    const kindLabel = kindLabels[item.toolKind] ?? item.toolKind;
    const kind = item.title.toLowerCase().startsWith(kindLabel.toLowerCase()) ? undefined : h("span", "tool-kind", kindLabel);
    const title = h("span", "tool-title", item.title);
    const summary = h(
        "summary",
        "tool-summary",
        kind,
        title,
        status,
        copyButton("Copy tool call", () => toolText(item)),
    );

    const body = h("div", "tool-body");
    const command = asString(asRecord(item.rawInput)?.command);
    if (command && command !== item.title) {
        body.append(codeBlock(command, "bash", "Command"));
    }
    const locations = item.locations.map(asRecord).filter((location): location is JsonRecord => location !== undefined);
    if (locations.length > 0) {
        body.append(
            h(
                "ul",
                "tool-locations",
                ...locations.map((location) => {
                    const line = asNumber(location.line);
                    return h("li", undefined, `${asString(location.path) ?? ""}${line === undefined ? "" : `:${line}`}`);
                }),
            ),
        );
    }
    let hasDiff = false;
    for (const entry of item.content) {
        const content = asRecord(entry);
        switch (content?.type) {
            case "content": {
                const block = asRecord(content.content) ?? {};
                body.append(
                    block.type === "text"
                        ? h("div", "tool-output", codeBlock(asString(block.text) ?? "", undefined, "Output"))
                        : contentBlock(block),
                );
                break;
            }
            case "diff":
                hasDiff = true;
                body.append(diffElement(content));
                break;
            case "terminal":
                body.append(h("div", "note note-info", "Terminal output is shown by the harness."));
                break;
            default:
                body.append(unknownElement(asString(content?.type) ?? "tool content", entry));
        }
    }
    const details = h("details", "tool", summary, body);
    // Edits stay open, since the diff is the result. Output is opened by the person.
    details.open = hasDiff || item.status === "failed";
    return [details];
}

function diffText(diff: JsonRecord): string {
    const path = asString(diff.path) ?? "";
    const patch = structuredPatch(path, path, asString(diff.oldText) ?? "", asString(diff.newText) ?? "", "", "", { context: 3 });
    const lines = [`--- ${path}`, `+++ ${path}`];
    for (const hunk of patch.hunks) {
        lines.push(`@@ -${hunk.oldStart},${hunk.oldLines} +${hunk.newStart},${hunk.newLines} @@`, ...hunk.lines);
    }
    return lines.join("\n");
}

function diffElement(diff: JsonRecord): HTMLElement {
    const path = asString(diff.path) ?? "";
    const oldText = asString(diff.oldText);
    const patch = structuredPatch(path, path, oldText ?? "", asString(diff.newText) ?? "", "", "", { context: 3 });
    const rows: HTMLElement[] = [];
    for (const hunk of patch.hunks) {
        rows.push(h("div", "diff-hunk", `@@ -${hunk.oldStart},${hunk.oldLines} +${hunk.newStart},${hunk.newLines} @@`));
        let oldLine = hunk.oldStart;
        let newLine = hunk.newStart;
        for (const line of hunk.lines) {
            const sign = line[0];
            if (sign === "\\") {
                continue;
            }
            const kind = sign === "+" ? "added" : sign === "-" ? "removed" : "context";
            const oldNumber = kind === "added" ? "" : String(oldLine++);
            const newNumber = kind === "removed" ? "" : String(newLine++);
            rows.push(
                h(
                    "div",
                    `diff-line diff-${kind}`,
                    h("span", "diff-number", oldNumber),
                    h("span", "diff-number", newNumber),
                    h("span", "diff-text", line.slice(1) || " "),
                ),
            );
        }
    }
    const label = oldText === undefined || oldText === null ? `${path} (new file)` : path;
    return h(
        "div",
        "diff",
        h(
            "div",
            "code-header",
            h("span", "code-label", label),
            copyButton("Copy diff", () => diffText(diff)),
        ),
        h("div", "diff-rows", ...rows),
    );
}

const planMarks: Record<string, string> = { completed: "✓", in_progress: "◐", pending: "○" };

function drawPlan(item: ItemOf<"plan">): Node[] {
    const text =
        item.markdown ??
        item.entries.map((entry) => `${planMarks[asString(entry.status) ?? ""] ?? "○"} ${asString(entry.content) ?? ""}`).join("\n");
    const body = item.markdown
        ? h("div", "markdown", renderMarkdown(item.markdown))
        : h(
              "ol",
              "plan-entries",
              ...item.entries.map((entry) => {
                  const status = asString(entry.status) ?? "pending";
                  return h(
                      "li",
                      `plan-entry plan-${status}`,
                      h("span", "plan-mark", planMarks[status] ?? "○"),
                      h("span", undefined, asString(entry.content) ?? ""),
                  );
              }),
          );
    return [header("Plan", () => text), body];
}

function drawUsage(item: ItemOf<"usage">): Node[] {
    const parts = [`${item.used.toLocaleString()} of ${item.size.toLocaleString()} tokens`];
    const amount = asNumber(item.cost?.amount);
    const currency = asString(item.cost?.currency);
    if (amount !== undefined && currency) {
        try {
            parts.push(amount.toLocaleString(undefined, { style: "currency", currency, maximumFractionDigits: 4 }));
        } catch {
            parts.push(`${amount} ${currency}`);
        }
    }
    const percent = item.size > 0 ? Math.min(100, (item.used / item.size) * 100) : 0;
    const fill = h("div", "usage-fill");
    fill.style.width = `${percent}%`;
    return [h("div", "usage", h("div", "usage-meter", fill), h("span", undefined, parts.join(" · ")))];
}

function drawCompaction(item: ItemOf<"compaction">): Node[] {
    const label =
        item.status === "completed"
            ? "Compacted the conversation"
            : item.status === "failed"
              ? "Compacting failed"
              : item.status === "cancelled"
                ? "Compacting cancelled"
                : "Compacting the conversation…";
    const summary = partsText(item.summary);
    const body = h(
        "div",
        "message-body",
        h("div", "markdown", renderMarkdown(summary)),
        item.error ? h("div", "note note-error", item.error) : undefined,
    );
    return [
        h(
            "details",
            "thought",
            h("summary", undefined, h("span", "item-title", label), summary ? copyButton("Copy summary", () => summary) : undefined),
            body,
        ),
    ];
}

function answeredLine(answeredBy: string | null | undefined, outcome: string): string {
    if (answeredBy === undefined) {
        return "Waiting for an answer";
    }
    return answeredBy === null ? outcome : `${outcome} on ${answeredBy}`;
}

function drawPermission(item: ItemOf<"permission">): Node[] {
    const toolCall = asRecord(item.request.toolCall) ?? {};
    const options = asArray(item.request.options).map(asRecord);
    const title = asString(toolCall.title) ?? "a tool call";
    let outcome = "Cancelled";
    if (item.outcome?.outcome === "selected") {
        const chosen = options.find((option) => option?.optionId === item.outcome?.optionId);
        outcome = `Answered “${asString(chosen?.name) ?? asString(item.outcome.optionId) ?? "?"}”`;
    }
    const state = item.answeredBy === undefined ? "waiting" : item.outcome?.outcome === "selected" ? "answered" : "cancelled";
    const command = asString(asRecord(toolCall.rawInput)?.command);
    const record = `Permission asked: ${title}\n${answeredLine(item.answeredBy, outcome)}`;
    return [
        h(
            "div",
            `record record-${state}`,
            header("Permission asked", () => record),
            h("div", "record-subject", title),
            command && command !== title ? codeBlock(command, "bash", "Command") : undefined,
            h("div", "record-answer", answeredLine(item.answeredBy, outcome)),
        ),
    ];
}

function drawForm(item: ItemOf<"form">): Node[] {
    const message = asString(item.request.message) ?? "";
    const url = asString(item.request.url);
    let outcome = "Cancelled";
    const action = asString(item.response?.action);
    if (item.completed) {
        outcome = "Completed";
    } else if (action === "accept") {
        outcome = "Accepted";
    } else if (action === "decline") {
        outcome = "Declined";
    }
    const content = item.response?.content;
    const record = `${message}\n${answeredLine(item.answeredBy, outcome)}`;
    return [
        h(
            "div",
            `record record-${item.answeredBy === undefined && !item.completed ? "waiting" : "answered"}`,
            header(url ? "Sign-in asked" : "Question asked", () => record),
            h("div", "record-subject", message),
            url ? h("div", "resource-uri", url) : undefined,
            content !== undefined ? codeBlock(prettyJson(content), "json", "Answer") : undefined,
            h(
                "div",
                "record-answer",
                item.completed && item.answeredBy === undefined ? "Completed" : answeredLine(item.answeredBy, outcome),
            ),
        ),
    ];
}
