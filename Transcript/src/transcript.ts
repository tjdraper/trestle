import { post } from "./bridge.ts";
import { compileGrammars } from "./highlight.ts";
import {
    imageFailed,
    imageLoaded,
    releaseImages,
    sessionImageFailed,
    sessionImageLoaded,
    setRunner,
    setTrustedImageHosts,
} from "./images.ts";
import { asArray, asRecord, asString } from "./json.ts";
import { VirtualList } from "./list.ts";
import { setWrapsCode } from "./markdown.ts";
import { Pieces } from "./pieces.ts";
import { sessionLinkChanged } from "./sessionLinks.ts";

// What the app sends in, one message per `trestle.receive` call:
//
// - `{type: "events", messages: [{method, params}]}`: the protocol's session notifications, as the
//   runner sent them (`session/event`, `session/reset`, `permission/requested`, and so on).
//   With `hold: true`, they're applied without being drawn yet.
// - `{type: "clear", more?, title?, hold?}`: a new session, or a full replay after reconnecting.
//   `more` is whether the session has something before the events that follow, and `title` the one it
//   had when it was opened. With `hold: true`, the list
//   keeps showing what it had until something is drawn, which replaces it.
// - `{type: "earlier", messages, before: "newest" | "jumpedTo", more, hold?}`: what comes just before
//   what's drawn, or before the part jumped to. It goes in once nobody's scroll is moving the list.
// - `{type: "part", messages, more, gap, messageId?, hold?}`: a part from further back, shown at the
//   message, or at its start without one. `gap` is whether something is missing after it.
// - `{type: "appearance", colorScheme, properties, wrapsCode}`: `light` or `dark`, CSS custom
//   properties for the platform's fonts and colors, such as `--text` or `--font-body`, and whether
//   code blocks start wrapped.
// - `{type: "scrollTo", messageId}`, `{type: "scroll", to: "end" | "top" | "pageUp" | "pageDown"}`.
// - `{type: "caughtUp"}`: the whole replay has arrived; answered with `painted` once it's drawn.
// - `{type: "trustedImageHosts", hosts}`, `{type: "imageLoaded", requestId, data, mimeType}`, and
//   `{type: "imageFailed", requestId, message}`, for Markdown images a person chose to load.
// - `{type: "sessionImage", imageId, data}` and `{type: "sessionImageFailed", imageId}`, for an image
//   the runner left out of the session, after `imagesNear` asked for it.
// - `{type: "runner", name, imagesTrusted}`: the session's runner, and whether its image files load
//   without asking.

const pieces = new Pieces();
const root = document.getElementById("transcript");
const list = root ? new VirtualList(root) : undefined;

// Set by a `clear` that waits for what replaces the session, so the list keeps showing what it had
// with no frame drawn in between.
let clearListAtCommit = false;
// Pieces waiting to go in above what's drawn, and the messages held for the next of them.
let waitingAbove: (() => void)[] = [];
let heldMessages: unknown[] = [];

function clear(more: boolean, title: string | undefined): void {
    pieces.reset(more, title);
    waitingAbove = [];
    heldMessages = [];
    releaseImages();
}

function apply(method: string, params: unknown): void {
    if (method === "session/reset") {
        clear(false, asString(asRecord(asRecord(params)?.session)?.title));
        list?.clear();
        return;
    }
    pieces.apply(method, params);
}

function commit(): void {
    if (clearListAtCommit) {
        clearListAtCommit = false;
        list?.clear();
    }
    const { items, changed, added } = pieces.take();
    list?.setItems(items, changed, added);
}

function insertAbove(): void {
    if (waitingAbove.length === 0) {
        return;
    }
    for (const insert of waitingAbove.splice(0)) {
        insert();
    }
    const { items, changed } = pieces.take();
    list?.insertAbove(items, changed);
}

function scrollToMessage(messageId: string): void {
    const { items, changed, added } = pieces.take();
    list?.setItems(items, changed, added);
    const index = items.findIndex((item) => item.kind === "message" && item.messageId === messageId);
    if (index >= 0) {
        list?.scrollToItem(index);
    }
}

// A message's events, after any held for it.
function takeMessages(message: Record<string, unknown>): unknown[] | undefined {
    heldMessages.push(...asArray(message.messages));
    return message.hold === true ? undefined : heldMessages.splice(0);
}

function receivePiece(message: Record<string, unknown>): void {
    const messages = takeMessages(message);
    if (!messages) {
        return;
    }
    const more = message.more === true;
    if (message.type === "earlier") {
        const before = message.before === "jumpedTo" ? "jumpedTo" : "newest";
        waitingAbove.push(() => pieces.prepend(messages, before, more));
        if (clearListAtCommit) {
            commit();
        }
        list?.whenStill(insertAbove);
        return;
    }
    for (const insert of waitingAbove.splice(0)) {
        insert();
    }
    pieces.jump(messages, more, message.gap === true);
    commit();
    const messageId = asString(message.messageId);
    if (messageId) {
        scrollToMessage(messageId);
    } else {
        list?.scrollToTop();
    }
}

function setAppearance(message: Record<string, unknown>): void {
    const scheme = asString(message.colorScheme);
    const style = document.documentElement.style;
    if (scheme === "light" || scheme === "dark") {
        style.colorScheme = scheme;
        document.documentElement.dataset.scheme = scheme;
    }
    const properties = asRecord(message.properties) ?? {};
    for (const [name, value] of Object.entries(properties)) {
        if (name.startsWith("--") && typeof value === "string") {
            style.setProperty(name, value);
        }
    }
    setWrapsCode(message.wrapsCode === true);
}

function receive(raw: unknown): void {
    const message = asRecord(raw);
    switch (asString(message?.type)) {
        case "events":
            for (const event of asArray(message?.messages)) {
                const record = asRecord(event);
                apply(asString(record?.method) ?? "", record?.params);
            }
            if (message?.hold !== true) {
                commit();
            }
            break;
        case "clear":
            clear(message?.more === true, asString(message?.title));
            if (message?.hold === true) {
                clearListAtCommit = true;
                break;
            }
            list?.clear();
            commit();
            break;
        case "earlier":
        case "part":
            if (message) {
                receivePiece(message);
            }
            break;
        case "appearance":
            if (message) {
                setAppearance(message);
                list?.relayout();
            }
            break;
        case "scrollTo":
            insertAbove();
            scrollToMessage(asString(message?.messageId) ?? "");
            break;
        case "scroll":
            switch (asString(message?.to)) {
                case "end":
                    list?.scrollToEnd();
                    break;
                case "top":
                    list?.scrollToTop();
                    break;
                case "pageUp":
                    list?.scrollBy(-1);
                    break;
                case "pageDown":
                    list?.scrollBy(1);
                    break;
            }
            break;
        case "caughtUp":
            // After the frame that draws what has arrived, once it's on screen.
            requestAnimationFrame(() => setTimeout(() => post({ type: "painted" })));
            break;
        case "trustedImageHosts":
            setTrustedImageHosts(asArray(message?.hosts).filter((host): host is string => typeof host === "string"));
            break;
        case "runner":
            setRunner(asString(message?.name) ?? "", message?.imagesTrusted === true);
            break;
        case "imageLoaded":
            imageLoaded(asString(message?.requestId) ?? "", asString(message?.data) ?? "", asString(message?.mimeType) ?? "");
            break;
        case "sessionImage":
            sessionImageLoaded(asString(message?.imageId) ?? "", asString(message?.data) ?? "");
            break;
        case "sessionImageFailed":
            sessionImageFailed(asString(message?.imageId) ?? "");
            break;
        case "sessionLink":
            sessionLinkChanged(
                asString(message?.url) ?? "",
                asString(message?.title) ?? "",
                asString(message?.status) ?? "",
                asString(message?.tone) ?? "",
            );
            break;
        case "imageFailed":
            imageFailed(asString(message?.requestId) ?? "", asString(message?.message) ?? "The image couldn't be loaded.");
            break;
    }
}

window.trestle = {
    receive,
    // For the benchmark and the tests: draws now instead of at the next frame.
    flush: () => list?.flush(),
};

post({ type: "ready" });
compileGrammars();
