import { post } from "./bridge.ts";
import { h } from "./dom.ts";
import { pathElement, pathFromFileURL } from "./paths.ts";

// The page's content security policy allows images only from blob: URLs, so every image is bytes the
// transcript already holds. A Markdown image's URL is never given to the page to load: a request for a
// URL from agent output could send data out. The app fetches it after a person agrees, and passes the
// bytes in (§10 of the plan).

const drawableTypes = new Set(["image/png", "image/jpeg", "image/gif", "image/webp"]);

function decodeBase64(data: string): Uint8Array<ArrayBuffer> | undefined {
    try {
        const binary = atob(data);
        const bytes = new Uint8Array(binary.length);
        for (let index = 0; index < binary.length; index++) {
            bytes[index] = binary.charCodeAt(index);
        }
        return bytes;
    } catch {
        return undefined;
    }
}

function objectURL(data: string, mimeType: string): string | undefined {
    const type = mimeType === "image/jpg" ? "image/jpeg" : mimeType;
    if (!drawableTypes.has(type)) {
        return undefined;
    }
    const bytes = decodeBase64(data);
    return bytes ? URL.createObjectURL(new Blob([bytes], { type })) : undefined;
}

// A drawn image opens larger in the app, from the bytes the transcript holds, since the page can't
// read a blob: URL back under its content security policy.
function previewable(image: HTMLImageElement, data: string, mimeType: string, name: string): void {
    image.classList.add("previewable-image");
    image.tabIndex = 0;
    image.setAttribute("role", "button");
    image.setAttribute("aria-label", image.alt ? `Preview ${image.alt}` : "Preview image");
    const preview = () => post({ type: "previewImage", data, mimeType, name });
    const pressed = longPress(image, (x, y) => post({ type: "imageMenu", data, mimeType, name, x, y }));
    image.addEventListener("click", () => {
        if (!pressed()) {
            preview();
        }
    });
    image.addEventListener("keydown", (event) => {
        if (event.key === "Enter" || event.key === " ") {
            event.preventDefault();
            preview();
        }
    });
}

// A touch held still on an image shows the app's menu for it, in place of WebKit's, whose Share
// hands over the image's blob: address with it, which an app such as Messages sends as text. Returns
// whether the touch that just ended showed it, so it doesn't also count as a tap.
function longPress(element: HTMLElement, show: (x: number, y: number) => void): () => boolean {
    let timer: ReturnType<typeof setTimeout> | undefined;
    let start = { x: 0, y: 0 };
    let shown = false;
    const cancel = () => {
        clearTimeout(timer);
        timer = undefined;
    };
    element.addEventListener(
        "touchstart",
        (event) => {
            const touch = event.touches[0];
            if (!touch || event.touches.length > 1) {
                cancel();
                return;
            }
            shown = false;
            start = { x: touch.clientX, y: touch.clientY };
            timer = setTimeout(() => {
                timer = undefined;
                shown = true;
                show(start.x, start.y);
            }, 500);
        },
        { passive: true },
    );
    element.addEventListener(
        "touchmove",
        (event) => {
            const touch = event.touches[0];
            if (touch && Math.hypot(touch.clientX - start.x, touch.clientY - start.y) > 10) {
                cancel();
            }
        },
        { passive: true },
    );
    element.addEventListener("touchend", cancel);
    element.addEventListener("touchcancel", cancel);
    return () => {
        const wasShown = shown;
        shown = false;
        return wasShown;
    };
}

function fileName(location: string): string {
    return location.split(/[/?#]/).filter(Boolean).pop() ?? "Image";
}

// Keyed by the content block itself, so an element drawn again after scrolling reuses its URL.
const contentURLs = new WeakMap<object, string | null>();
const allURLs = new Set<string>();

export function acpImage(block: object, data: string, mimeType: string): HTMLElement {
    let url = contentURLs.get(block);
    if (url === undefined) {
        url = objectURL(data, mimeType) ?? null;
        contentURLs.set(block, url);
        if (url) {
            allURLs.add(url);
        }
    }
    if (!url) {
        return h("div", "image-unavailable", `Image (${mimeType || "unknown type"}) that can't be shown`);
    }
    const image = h("img", "content-image");
    image.src = url;
    image.alt = "";
    image.decoding = "async";
    previewable(image, data, mimeType, "Image");
    return image;
}

interface RemoteImage {
    state: "waiting" | "loading" | "loaded" | "failed";
    objectURL?: string;
    data?: string;
    mimeType?: string;
    message?: string;
}

// An image from outside the session: a URL on the web, or a file on the session's runner, such as a
// screenshot the agent saved. Both are keyed by their source, so placeholders for the same image share
// its state.
interface Source {
    kind: "web" | "runner";
    location: string;
    alt: string;
}

const remoteImages = new Map<string, RemoteImage>();
const pendingRequests = new Map<string, string>();
const placeholderSources = new WeakMap<Element, Source>();
let trustedHosts = new Set<string>();
let runner = { name: "", trusted: false };
let nextRequest = 1;

function key(source: Source): string {
    return `${source.kind}:${source.location}`;
}

function httpsURL(source: string): URL | undefined {
    try {
        const url = new URL(source);
        return url.protocol === "https:" && url.hostname ? url : undefined;
    } catch {
        return undefined;
    }
}

function requestImage(source: Source): void {
    const sourceKey = key(source);
    const image = remoteImages.get(sourceKey);
    if (image && (image.state === "loading" || image.state === "loaded")) {
        return;
    }
    const requestId = `img_${nextRequest++}`;
    pendingRequests.set(requestId, sourceKey);
    remoteImages.set(sourceKey, { state: "loading" });
    if (source.kind === "web") {
        post({ type: "loadImage", requestId, url: source.location });
    } else {
        post({ type: "loadRunnerImage", requestId, path: source.location });
    }
    refreshPlaceholders(sourceKey);
}

function trustButton(source: Source): HTMLElement | undefined {
    if (source.kind === "runner") {
        const trust = h(
            "button",
            "image-button",
            runner.name ? `Always load images from ${runner.name}` : "Always load images from this runner",
        );
        trust.type = "button";
        trust.addEventListener("click", () => {
            post({ type: "trustRunnerImages" });
            runner.trusted = true;
            requestImage(source);
        });
        return trust;
    }
    const parsed = httpsURL(source.location);
    if (!parsed) {
        return undefined;
    }
    const trust = h("button", "image-button", `Always load images from ${parsed.hostname}`);
    trust.type = "button";
    trust.addEventListener("click", () => {
        post({ type: "trustImageHost", host: parsed.hostname });
        trustedHosts.add(parsed.hostname);
        requestImage(source);
    });
    return trust;
}

function fillPlaceholder(element: HTMLElement, source: Source): void {
    const image = remoteImages.get(key(source)) ?? { state: "waiting" };
    element.replaceChildren();
    if (image.state === "loaded" && image.objectURL) {
        const img = h("img", "content-image");
        img.src = image.objectURL;
        img.alt = source.alt;
        img.title = source.location;
        previewable(img, image.data ?? "", image.mimeType ?? "", fileName(source.location));
        element.append(img);
        return;
    }
    const label =
        source.kind === "runner"
            ? pathElement(source.location, source.location, "remote-image-url file-path")
            : h("div", "remote-image-url", source.location);
    element.append(h("div", "remote-image-title", source.alt ? `Image: ${source.alt}` : "Image"), label);
    if (source.kind === "web" && !httpsURL(source.location)) {
        element.append(h("div", "remote-image-note", "Only HTTPS images can be loaded."));
        return;
    }
    if (image.state === "loading") {
        element.append(h("div", "remote-image-note", "Loading…"));
        return;
    }
    if (image.state === "failed") {
        element.append(h("div", "remote-image-note", image.message ?? "The image couldn't be loaded."));
    }
    const load = h("button", "image-button", image.state === "failed" ? "Try again" : "Load image");
    load.type = "button";
    load.addEventListener("click", () => requestImage(source));
    element.append(h("div", "remote-image-actions", load, trustButton(source)));
}

function refreshPlaceholders(sourceKey: string): void {
    for (const element of document.querySelectorAll<HTMLElement>(".remote-image")) {
        const source = placeholderSources.get(element);
        if (source && key(source) === sourceKey) {
            fillPlaceholder(element, source);
        }
    }
}

function placeholder(source: Source, trusted: boolean): HTMLElement {
    const element = h("div", "remote-image");
    placeholderSources.set(element, source);
    if (trusted && !remoteImages.has(key(source))) {
        requestImage(source);
    }
    fillPlaceholder(element, source);
    return element;
}

// The file on the runner a Markdown image names: a `file:` URL, or a URL with no scheme, relative to
// the session's folder unless it's absolute.
export function runnerImagePath(url: string): string | undefined {
    return pathFromFileURL(url) ?? (/^[a-z][a-z0-9+.-]*:|^\/\//i.test(url) || url === "" ? undefined : url);
}

export function markdownImage(url: string, alt: string): HTMLElement {
    const path = runnerImagePath(url);
    if (path) {
        return runnerImage(path, alt);
    }
    const parsed = httpsURL(url);
    return placeholder({ kind: "web", location: url, alt }, parsed !== undefined && trustedHosts.has(parsed.hostname));
}

// An image file on the session's runner, which the app reads with `files/read` once a person chooses
// to, or at once from a runner they trust.
export function runnerImage(path: string, alt = ""): HTMLElement {
    return placeholder({ kind: "runner", location: path, alt }, runner.trusted);
}

export function setTrustedImageHosts(hosts: string[]): void {
    trustedHosts = new Set(hosts);
}

export function setRunner(name: string, trusted: boolean): void {
    runner = { name, trusted };
}

export function imageLoaded(requestId: string, data: string, mimeType: string): void {
    const sourceKey = pendingRequests.get(requestId);
    if (!sourceKey) {
        return;
    }
    pendingRequests.delete(requestId);
    const loaded = objectURL(data, mimeType);
    if (loaded) {
        allURLs.add(loaded);
        remoteImages.set(sourceKey, { state: "loaded", objectURL: loaded, data, mimeType });
    } else {
        remoteImages.set(sourceKey, { state: "failed", message: "The image isn't a PNG, JPEG, GIF, or WebP." });
    }
    refreshPlaceholders(sourceKey);
}

export function imageFailed(requestId: string, message: string): void {
    const sourceKey = pendingRequests.get(requestId);
    if (!sourceKey) {
        return;
    }
    pendingRequests.delete(requestId);
    remoteImages.set(sourceKey, { state: "failed", message });
    refreshPlaceholders(sourceKey);
}

export function releaseImages(): void {
    for (const url of allURLs) {
        URL.revokeObjectURL(url);
    }
    allURLs.clear();
    remoteImages.clear();
    pendingRequests.clear();
}
