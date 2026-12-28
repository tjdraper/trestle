import { asArray, asRecord, asString, type JsonRecord } from "./json.ts";

// Turns the protocol's session notifications into the transcript's items. ACP sends a message as many
// chunks and a tool call as a call and its updates, so each item gathers everything that belongs to it.

export type Role = "user" | "agent" | "thought";

export type Part = { type: "text"; text: string } | { type: "block"; block: JsonRecord };

type Notification = [method: string, params: unknown];

interface Base {
    key: number;
    version: number;
    subagent: string | undefined;
    // What finds the item again for a later update, such as its tool call's ID.
    lookup?: string;
    // What made the item, while its start may lie in a piece that hasn't loaded.
    notifications?: Notification[];
    // It was only updated here, so it's kept out of sight until its start loads.
    startsEarlier?: boolean;
    // It says nothing that isn't already known.
    isStale?: boolean;
    // It came with a piece from further back, so it's older than items drawn before it.
    isFromEarlier?: boolean;
}

// What a note reports, when that's only worth showing if it's a change.
type News =
    | { kind: "title"; title: string }
    // `isFinished` is whether the subagent had finished when its options came, or undefined while
    // that lies in a piece that hasn't loaded.
    | { kind: "options"; options: { id: string; name: string; value: string }[]; subagent: string; isFinished: boolean | undefined };

export type Item = Base &
    (
        | { kind: "message"; role: Role; messageId: string | undefined; parts: Part[] }
        | {
              kind: "tool";
              toolCallId: string;
              title: string;
              toolKind: string;
              status: string;
              content: unknown[];
              locations: unknown[];
              rawInput: unknown;
              // The harness's own name for the tool, from the Claude adapter's `_meta.claudeCode.toolName`.
              toolName: string | undefined;
          }
        | { kind: "plan"; entries: JsonRecord[]; markdown: string | undefined }
        | { kind: "note"; text: string; tone: "info" | "warning" | "error"; news?: News }
        | { kind: "compaction"; compactionId: string; status: string; summary: Part[]; error: string | undefined }
        | { kind: "subagent"; sessionId: string; title: string | undefined; state: string | undefined }
        | {
              kind: "permission";
              permissionId: string;
              request: JsonRecord;
              outcome: JsonRecord | undefined;
              answeredBy: string | null | undefined;
          }
        | {
              kind: "form";
              formId: string;
              request: JsonRecord;
              response: JsonRecord | undefined;
              answeredBy: string | null | undefined;
              completed: boolean;
              // The AskUserQuestion tool call it asks for, whose record stands for the form's.
              asksForTool: boolean;
          }
        | { kind: "unknown"; label: string; value: unknown }
        // Stands where messages haven't loaded: above everything, or between a place jumped to and the end.
        | { kind: "loading"; place: "top" | "gap" }
    );

// Claude Code's tool for asking a person questions, which the transcript draws as their record.
export const askUserQuestion = "AskUserQuestion";

export type ItemOf<K extends Item["kind"]> = Extract<Item, { kind: K }>;

type NewItem = Item extends infer T ? (T extends Item ? Omit<T, "key" | "version"> : never) : never;

const roles: Record<string, Role> = {
    user_message_chunk: "user",
    agent_message_chunk: "agent",
    agent_thought_chunk: "thought",
};

// Updates that describe the composer, the session's options, or what runs between turns rather than
// its conversation. The app reads these from the same stream, or from the runner, for its own controls.
const notDrawn = new Set([
    "available_commands_update",
    "prompt_suggestions_update",
    "cursor_update",
    "plan_removed",
    "async_task_spawned",
    "async_task_progress",
    "async_task_state_update",
]);

// States a subagent can still go on from. The Claude adapter names several for having ended.
const unfinished = new Set(["running", "pending", "in_progress"]);

let nextKey = 1;

export function newestItemKey(): number {
    return nextKey - 1;
}

// How recent an item is, for telling whether it came after something else did.
export function recency(item: Item): number {
    return item.isFromEarlier ? 0 : item.key;
}

// A run of the session's notifications with nothing missing in it. `isPartial` is whether something
// comes before it.
export class Session {
    items: Item[] = [];
    isPartial: boolean;
    private byKey = new Map<string, Item>();
    private lastTouched: Item | undefined;
    // Items changed since the view last drew, and whether any were added.
    changed = new Set<Item>();
    added = false;
    // The title the session had when it was opened.
    private openedTitle: string | undefined;
    private readonly isFromEarlier: boolean;

    constructor(isPartial = false, openedTitle?: string, isFromEarlier = false) {
        this.isPartial = isPartial;
        this.openedTitle = openedTitle;
        this.isFromEarlier = isFromEarlier;
    }

    apply(method: string, params: unknown): void {
        this.lastTouched = undefined;
        this.applyNotification(method, params);
        const item = this.lastTouched as Item | undefined;
        if (this.isPartial && item?.lookup && item.kind !== "message") {
            item.notifications = [...(item.notifications ?? []), [method, params]];
        }
    }

    // Puts what comes just before this in front of it. An item whose start is there takes what
    // happened to it here, and stays where it started.
    prepend(earlier: Session): void {
        for (const item of this.items) {
            const news = item.kind === "note" ? item.news : undefined;
            if (news?.kind === "options") {
                news.isFinished ??= earlier.hasFinished(news.subagent);
            }
        }
        const merged = new Set<Item>();
        for (const item of this.items) {
            if (item.kind === "message" && item.role === "user") {
                break;
            }
            const plan = item.kind === "plan" ? earlier.inTurn("plan", item.subagent) : undefined;
            if (item.kind === "plan" && plan) {
                plan.entries = item.entries;
                plan.markdown = item.markdown;
                earlier.touch(plan);
                merged.add(item);
            }
        }
        for (const item of this.items) {
            const start = item.lookup ? earlier.byKey.get(item.lookup) : undefined;
            if (!start) {
                continue;
            }
            if (item.kind === "message" && start.kind === "message") {
                for (const part of item.parts) {
                    appendPart(start.parts, part.type === "text" ? { type: "text", text: part.text } : part.block);
                }
                earlier.touch(start);
            }
            for (const [method, params] of item.notifications ?? []) {
                earlier.apply(method, params);
            }
            merged.add(item);
        }
        for (const [lookup, item] of this.byKey) {
            if (!merged.has(item)) {
                earlier.byKey.set(lookup, item);
            }
        }
        this.byKey = earlier.byKey;
        this.items = [...earlier.items, ...this.items.filter((item) => !merged.has(item))];
        this.changed = new Set([...earlier.changed, ...this.changed].filter((item) => !merged.has(item)));
        this.added = true;
        for (const item of this.items) {
            if (item.kind === "form" && !item.asksForTool && this.asksForTool(item.request, item.subagent)) {
                item.asksForTool = true;
                this.touch(item);
            }
        }
        this.isPartial = earlier.isPartial;
        if (!this.isPartial) {
            this.showWithoutStart();
        }
    }

    // Everything has loaded, so an item still without its start never had one here. An answer with no
    // request says nothing.
    private showWithoutStart(): void {
        this.items = this.items.filter((item) => !item.startsEarlier || (item.kind !== "permission" && item.kind !== "form"));
        for (const item of this.items) {
            delete item.notifications;
            if (item.startsEarlier) {
                delete item.startsEarlier;
                this.changed.add(item);
            }
        }
    }

    private hasFinished(subagent: string): boolean | undefined {
        const item = this.byKey.get(`subagent:${subagent}`);
        return item?.kind === "subagent" && item.state ? !unfinished.has(item.state) : undefined;
    }

    // Works out which notes are news, once everything that has come is in order. Claude's adapter
    // sends a session's title and its finished subagents' models again after each prompt.
    settleNews(): void {
        let title = this.openedTitle;
        const shown = new Map<string, string>();
        for (const item of this.items) {
            if (item.kind !== "note" || !item.news) {
                continue;
            }
            const news = item.news;
            let text: string | undefined;
            if (news.kind === "title") {
                text = news.title === title ? undefined : `Title set to “${news.title}”`;
                title = news.title;
            } else if (!news.isFinished && (news.isFinished === false || !this.isPartial)) {
                const changed = news.options.filter(({ id, value }) => shown.get(`${news.subagent}:${id}`) !== value);
                for (const { id, value } of changed) {
                    shown.set(`${news.subagent}:${id}`, value);
                }
                const subagent = this.byKey.get(`subagent:${news.subagent}`);
                const name = subagent?.kind === "subagent" && subagent.title ? ` “${subagent.title}”` : "";
                if (changed.length > 0) {
                    text = `Subagent${name} ${changed.map((option) => `${option.name.toLowerCase()}: ${option.value}`).join(" · ")}`;
                }
            }
            const isStale = text === undefined;
            if (isStale !== (item.isStale ?? false)) {
                item.isStale = isStale;
                this.added = true;
            }
            if (text !== undefined && text !== item.text) {
                item.text = text;
                item.version++;
                this.changed.add(item);
            }
        }
    }

    private asksForTool(request: JsonRecord, subagent: string | undefined): boolean {
        const toolCallId = asString(request.toolCallId);
        const tool = toolCallId ? this.byKey.get(`tool:${subagent ?? ""}:${toolCallId}`) : undefined;
        return tool?.kind === "tool" && tool.toolName === askUserQuestion;
    }

    private applyNotification(method: string, params: unknown): void {
        const p = asRecord(params);
        if (!p) {
            return;
        }
        const subagent = asString(p.subagent);
        switch (method) {
            case "session/event":
                this.applyUpdate(asRecord(p.update), subagent);
                break;
            case "permission/requested": {
                const permissionId = asString(p.permissionId) ?? "";
                this.push(
                    {
                        kind: "permission",
                        permissionId,
                        request: asRecord(p.request) ?? {},
                        outcome: undefined,
                        answeredBy: undefined,
                        subagent,
                    },
                    `permission:${permissionId}`,
                );
                break;
            }
            case "permission/resolved": {
                const permissionId = asString(p.permissionId) ?? "";
                const item =
                    this.byKey.get(`permission:${permissionId}`) ??
                    this.pushWithoutStart(
                        { kind: "permission", permissionId, request: {}, outcome: undefined, answeredBy: undefined, subagent },
                        `permission:${permissionId}`,
                    );
                if (item?.kind === "permission") {
                    item.outcome = asRecord(p.outcome);
                    item.answeredBy = p.answeredBy === null ? null : asString(asRecord(p.answeredBy)?.name);
                    this.touch(item);
                }
                break;
            }
            case "form/requested": {
                const formId = asString(p.formId) ?? "";
                const request = asRecord(p.request) ?? {};
                this.push(
                    {
                        kind: "form",
                        formId,
                        request,
                        response: undefined,
                        answeredBy: undefined,
                        completed: false,
                        asksForTool: this.asksForTool(request, subagent),
                        subagent,
                    },
                    `form:${formId}`,
                );
                break;
            }
            case "form/resolved": {
                const formId = asString(p.formId) ?? "";
                const item =
                    this.byKey.get(`form:${formId}`) ??
                    this.pushWithoutStart(
                        {
                            kind: "form",
                            formId,
                            request: {},
                            response: undefined,
                            answeredBy: undefined,
                            completed: false,
                            asksForTool: false,
                            subagent,
                        },
                        `form:${formId}`,
                    );
                if (item?.kind === "form") {
                    item.response = asRecord(p.response) ?? item.response;
                    if (p.answeredBy !== undefined) {
                        item.answeredBy = p.answeredBy === null ? null : asString(asRecord(p.answeredBy)?.name);
                    }
                    item.completed = item.completed || p.completed === true;
                    this.touch(item);
                }
                break;
            }
        }
    }

    private push(fields: NewItem, lookup?: string): Item {
        const item = { ...fields, key: nextKey++, version: 0, isFromEarlier: this.isFromEarlier } as Item;
        this.items.push(item);
        if (lookup) {
            item.lookup = lookup;
            this.byKey.set(lookup, item);
        }
        this.lastTouched = item;
        this.changed.add(item);
        this.added = true;
        return item;
    }

    // An item whose start may lie in a piece that hasn't loaded.
    private pushWithoutStart(fields: NewItem, lookup: string): Item | undefined {
        if (!this.isPartial) {
            return undefined;
        }
        const item = this.push(fields, lookup);
        item.startsEarlier = true;
        return item;
    }

    private touch(item: Item): void {
        this.lastTouched = item;
        item.version++;
        this.changed.add(item);
    }

    // The last item since the person's latest prompt, so a turn's plan updates in place.
    private inTurn<K extends Item["kind"]>(kind: K, subagent: string | undefined): ItemOf<K> | undefined {
        for (let index = this.items.length - 1; index >= 0; index--) {
            const item = this.items[index];
            if (!item || (item.kind === "message" && item.role === "user")) {
                return undefined;
            }
            if (item.kind === kind && item.subagent === subagent) {
                return item as ItemOf<K>;
            }
        }
        return undefined;
    }

    private applyUpdate(update: JsonRecord | undefined, subagent: string | undefined): void {
        if (!update) {
            return;
        }
        const kind = asString(update.sessionUpdate) ?? "";
        const role = roles[kind];
        if (role) {
            this.appendChunk(role, asString(update.messageId), update.content, subagent);
            return;
        }
        if (notDrawn.has(kind)) {
            return;
        }
        switch (kind) {
            case "tool_call":
            case "tool_call_update":
                this.applyToolCall(update, subagent);
                return;
            case "plan":
                this.applyPlan(asArray(update.entries), undefined, subagent);
                return;
            case "plan_update": {
                const plan = asRecord(update.plan);
                if (plan?.type === "items") {
                    this.applyPlan(asArray(plan.entries), undefined, subagent);
                } else if (plan?.type === "markdown") {
                    this.applyPlan([], asString(plan.markdown) ?? asString(plan.content) ?? "", subagent);
                } else {
                    this.unknown(kind, update, subagent);
                }
                return;
            }
            // The app shows the context window by its prompt box, so the conversation stays the
            // conversation.
            case "usage_update":
                return;
            case "session_info_update": {
                const title = asString(update.title);
                if (title) {
                    this.push({ kind: "note", text: "", tone: "info", subagent, news: { kind: "title", title } });
                }
                return;
            }
            case "current_mode_update":
                this.note(`Mode changed to ${asString(update.currentModeId) ?? "an unknown mode"}`, "info", subagent);
                return;
            case "config_option_update": {
                const options = asArray(update.configOptions)
                    .map(asRecord)
                    .flatMap((option) => {
                        if (!option) {
                            return [];
                        }
                        const value = option.currentValue;
                        const named = asArray(option.options)
                            .map(asRecord)
                            .find((choice) => choice?.value === value);
                        const name = asString(option.name) ?? asString(option.id) ?? "Option";
                        return [{ id: asString(option.id) ?? name, name, value: asString(named?.name) ?? String(value) }];
                    });
                if (options.length > 0 && subagent) {
                    const news: News = { kind: "options", options, subagent, isFinished: this.hasFinished(subagent) };
                    this.push({ kind: "note", text: "", tone: "info", subagent, news });
                } else if (options.length > 0) {
                    this.note(options.map(({ name, value }) => `${name}: ${value}`).join(" · "), "info", subagent);
                }
                return;
            }
            case "notice": {
                const severity = asString(update.severity);
                this.note(
                    asString(update.title) ?? "Notice",
                    severity === "error" ? "error" : severity === "warning" ? "warning" : "info",
                    subagent,
                );
                return;
            }
            case "compaction_update":
            case "compaction_summary_chunk":
                this.applyCompaction(update, kind === "compaction_summary_chunk", subagent);
                return;
            // The Claude adapter sends these two in place of subagent_update to a client it takes for
            // JetBrains Air, as it takes the runner.
            case "subagent_spawned":
            case "subagent_state_update":
            case "subagent_update": {
                const sessionId = asString(update.sessionId) ?? asString(update.subagentSessionId) ?? "";
                const existing = this.byKey.get(`subagent:${sessionId}`);
                const title = asString(update.title) ?? asString(update.name);
                const state =
                    asString(asRecord(update.state)?.state) ??
                    asString(update.state) ??
                    (kind === "subagent_spawned" ? "running" : undefined);
                if (existing?.kind === "subagent") {
                    existing.title = title ?? existing.title;
                    existing.state = state ?? existing.state;
                    this.touch(existing);
                } else {
                    const item = this.push({ kind: "subagent", sessionId, title, state, subagent }, `subagent:${sessionId}`);
                    if (this.isPartial && kind === "subagent_state_update") {
                        item.startsEarlier = true;
                    }
                }
                return;
            }
            case "session_message":
                for (const block of asArray(update.content)) {
                    this.appendChunk("agent", asString(update.messageId), block, subagent);
                }
                return;
            case "session_message_chunk":
                this.appendChunk("agent", asString(update.messageId), update.content, subagent);
                return;
            case "_trestle_too_large": {
                const size = Number(update.size) || 0;
                this.note(
                    `An update (${asString(update.kind) ?? "unknown"}) of ${formatBytes(size)} was too large to show.`,
                    "warning",
                    subagent,
                );
                return;
            }
            default:
                this.unknown(kind, update, subagent);
        }
    }

    private appendChunk(role: Role, messageId: string | undefined, content: unknown, subagent: string | undefined): void {
        const block = asRecord(content);
        if (!block) {
            return;
        }
        let message: Item | undefined;
        if (messageId) {
            message = this.byKey.get(`message:${role}:${subagent ?? ""}:${messageId}`);
        } else {
            const last = this.items[this.items.length - 1];
            if (last?.kind === "message" && last.role === role && last.subagent === subagent && !last.messageId) {
                message = last;
            }
        }
        if (message?.kind !== "message") {
            message = this.push(
                { kind: "message", role, messageId, parts: [], subagent },
                messageId ? `message:${role}:${subagent ?? ""}:${messageId}` : undefined,
            );
        }
        if (message.kind !== "message") {
            return;
        }
        appendPart(message.parts, block);
        this.touch(message);
    }

    private applyToolCall(update: JsonRecord, subagent: string | undefined): void {
        const toolCallId = asString(update.toolCallId) ?? "";
        const existing = this.byKey.get(`tool:${subagent ?? ""}:${toolCallId}`);
        const tool =
            existing?.kind === "tool"
                ? existing
                : this.push(
                      {
                          kind: "tool",
                          toolCallId,
                          title: "Tool call",
                          toolKind: "other",
                          status: "pending",
                          content: [],
                          locations: [],
                          rawInput: undefined,
                          toolName: undefined,
                          subagent,
                      },
                      `tool:${subagent ?? ""}:${toolCallId}`,
                  );
        if (tool.kind !== "tool") {
            return;
        }
        if (!existing && this.isPartial && update.sessionUpdate === "tool_call_update") {
            tool.startsEarlier = true;
        }
        tool.title = asString(update.title) ?? tool.title;
        tool.toolKind = asString(update.kind) ?? tool.toolKind;
        tool.status = asString(update.status) ?? tool.status;
        tool.toolName = asString(asRecord(asRecord(update._meta)?.claudeCode)?.toolName) ?? tool.toolName;
        // ACP replaces a tool call's content and locations with each update that carries them.
        if (Array.isArray(update.content)) {
            tool.content = update.content;
        }
        if (Array.isArray(update.locations)) {
            tool.locations = update.locations;
        }
        if (update.rawInput !== undefined) {
            tool.rawInput = update.rawInput;
        }
        this.touch(tool);
    }

    private applyPlan(entries: unknown[], markdown: string | undefined, subagent: string | undefined): void {
        const fields = { entries: entries.map(asRecord).filter((entry): entry is JsonRecord => entry !== undefined), markdown };
        const plan = this.inTurn("plan", subagent);
        if (plan) {
            Object.assign(plan, fields);
            this.touch(plan);
        } else {
            this.push({ kind: "plan", ...fields, subagent });
        }
    }

    private applyCompaction(update: JsonRecord, isChunk: boolean, subagent: string | undefined): void {
        const compactionId = asString(update.compactionId) ?? "";
        const existing = this.byKey.get(`compaction:${compactionId}`);
        const item =
            existing?.kind === "compaction"
                ? existing
                : this.push(
                      { kind: "compaction", compactionId, status: "in_progress", summary: [], error: undefined, subagent },
                      `compaction:${compactionId}`,
                  );
        if (item.kind !== "compaction") {
            return;
        }
        if (!existing && this.isPartial && isChunk) {
            item.startsEarlier = true;
        }
        if (isChunk) {
            const block = asRecord(update.content);
            if (block) {
                appendPart(item.summary, block);
            }
        } else {
            item.status = asString(update.status) ?? item.status;
            item.error = asString(update.error) ?? item.error;
            if (Array.isArray(update.summary)) {
                item.summary = [];
                for (const block of update.summary) {
                    const record = asRecord(block);
                    if (record) {
                        appendPart(item.summary, record);
                    }
                }
            }
        }
        this.touch(item);
    }

    private note(text: string, tone: "info" | "warning" | "error", subagent: string | undefined): void {
        this.push({ kind: "note", text, tone, subagent });
    }

    private unknown(label: string, value: unknown, subagent: string | undefined): void {
        this.push({ kind: "unknown", label: label || "update", value, subagent });
    }
}

function appendPart(parts: Part[], block: JsonRecord): void {
    const last = parts[parts.length - 1];
    if (block.type === "text" && typeof block.text === "string") {
        if (last?.type === "text") {
            last.text += block.text;
        } else {
            parts.push({ type: "text", text: block.text });
        }
    } else {
        parts.push({ type: "block", block });
    }
}

export function formatBytes(bytes: number): string {
    if (bytes < 1024) {
        return `${bytes} bytes`;
    }
    const units = ["KB", "MB", "GB"];
    let value = bytes / 1024;
    let unit = 0;
    while (value >= 1024 && unit < units.length - 1) {
        value /= 1024;
        unit++;
    }
    return `${value.toFixed(value < 10 ? 1 : 0)} ${units[unit]}`;
}
