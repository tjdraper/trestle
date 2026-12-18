import { post } from "./bridge.ts";
import { compileGrammars } from "./highlight.ts";
import { imageFailed, imageLoaded, releaseImages, setRunner, setTrustedImageHosts } from "./images.ts";
import { asArray, asNumber, asRecord, asString } from "./json.ts";
import { VirtualList } from "./list.ts";
import { setWrapsCode } from "./markdown.ts";
import { Session } from "./session.ts";
import { sessionLinkChanged } from "./sessionLinks.ts";

// What the app sends in, one message per `trestle.receive` call:
//
// - `{type: "events", messages: [{method, params}]}`: the protocol's session notifications, as the
//   runner sent them (`session/event`, `session/reset`, `permission/requested`, and so on).
// - `{type: "clear", reserve?}`: a new session, or a full replay after reconnecting. `reserve` is
//   how many events come before the ones that follow, drawn later, to keep room above them for.
//   With `deferred: true`, the list keeps showing what it had until the next `events` without
//   `hold: true`, which replaces it. `hold: true` applies events without drawing them yet.
// - `{type: "appearance", colorScheme, properties, wrapsCode}`: `light` or `dark`, CSS custom
//   properties for the platform's fonts and colors, such as `--text` or `--font-body`, and whether
//   code blocks start wrapped.
// - `{type: "scrollTo", messageId}`, `{type: "scroll", to: "end" | "top" | "pageUp" | "pageDown"}`.
// - `{type: "caughtUp"}`: the whole replay has arrived; answered with `painted` once it's drawn.
// - `{type: "trustedImageHosts", hosts}`, `{type: "imageLoaded", requestId, data, mimeType}`, and
//   `{type: "imageFailed", requestId, message}`, for Markdown images a person chose to load.
// - `{type: "runner", name, imagesTrusted}`: the session's runner, and whether its image files load
//   without asking.

const session = new Session();
const root = document.getElementById("transcript");
const list = root ? new VirtualList(root) : undefined;

function apply(method: string, params: unknown): void {
    if (method === "session/reset") {
        session.reset();
        list?.clear();
        return;
    }
    session.apply(method, params);
}

// Set by a `clear` that waits for the events replacing the session, so the list keeps showing
// what it had until they're all applied, with no frame drawn in between.
let clearListAtCommit = false;

function commit(): void {
    if (clearListAtCommit) {
        clearListAtCommit = false;
        list?.replaceEnd();
    }
    list?.setItems(session.items, session.changed, session.added);
    session.changed.clear();
    session.added = false;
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
            session.reset();
            releaseImages();
            if (message?.deferred === true) {
                clearListAtCommit = true;
                break;
            }
            list?.clear(asNumber(message?.reserve) ?? 0);
            commit();
            break;
        case "appearance":
            if (message) {
                setAppearance(message);
                list?.relayout();
            }
            break;
        case "scrollTo": {
            const index = session.indexOfMessage(asString(message?.messageId) ?? "");
            if (index >= 0) {
                list?.scrollToItem(index);
            }
            break;
        }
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
