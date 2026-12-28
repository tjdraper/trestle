import { post } from "./bridge.ts";
import { h } from "./dom.ts";
import { imageURL } from "./imageBytes.ts";
import { asNumber, asRecord, asString, type JsonRecord } from "./json.ts";
import { pathElement, pathFromFileURL } from "./paths.ts";
import { longPress } from "./press.ts";
import { newestItemKey } from "./session.ts";

// The page's content security policy allows images only from blob: URLs, so every image is bytes the
// transcript already holds. A Markdown image's URL is never given to the page to load: a request for a
// URL from agent output could send data out. The app fetches it after a person agrees, and passes the
// bytes in (§10 of the plan).

// A drawn image opens larger in the app, from the bytes the transcript holds, since the page can't
// read a blob: URL back under its content security policy.
function previewable(image: HTMLImageElement, data: string, mimeType: string, name: string): void {
    image.classList.add("previewable-image");
    image.tabIndex = 0;
    image.setAttribute("role", "button");
    image.setAttribute("aria-label", image.alt ? `Preview ${image.alt}` : "Preview image");
    const preview = () => post({ type: "previewImage", data, mimeType, name });
    // The app's menu replaces WebKit's for a held touch, since WebKit's Share hands over the image's
    // blob: address, which an app such as Messages sends as text.
    const pressed = longPress(image, 500, (x, y) => post({ type: "imageMenu", data, mimeType, name, x, y }));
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

function fileName(location: string): string {
    return location.split(/[/?#]/).filter(Boolean).pop() ?? "Image";
}

// Keyed by the content block itself, so an element drawn again after scrolling reuses its URL.
const contentURLs = new WeakMap<object, string | null>();
const allURLs = new Set<string>();

export function acpImage(block: object, data: string, mimeType: string): HTMLElement {
    let url = contentURLs.get(block);
    if (url === undefined) {
        url = imageURL(data, mimeType) ?? null;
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

// An image the runner left out of the session (`Protocol/spec.md` §9, In pieces). A box its size holds
// its place, and the app is told which are near the screen, so it fetches only those.
interface LeftOutImage {
    block: JsonRecord;
    mimeType: string;
    size: { width: number; height: number } | undefined;
    box: HTMLElement;
    failed: boolean;
}

const leftOutImages = new Map<string, LeftOutImage>();
const leftOutIds = new WeakMap<Element, string>();
const nearImages = new Set<string>();
let postedNear = "[]";
let postsNearSoon = false;
let nearObserver: IntersectionObserver | undefined;
// How far from the screen an image is asked for, and how long to gather changes while scrolling.
const nearDistance = 800;
const nearWait = 60;

function reserveSize(element: HTMLElement, { width, height }: { width: number; height: number }): void {
    element.style.aspectRatio = `${width} / ${height}`;
    element.style.width = `min(100%, ${width}px, var(--image-max-height) * ${width / height})`;
}

export function leftOutImage(block: JsonRecord): HTMLElement | undefined {
    const about = asRecord(asRecord(block._meta)?.trestle);
    const imageId = asString(about?.imageId);
    if (!imageId) {
        return undefined;
    }
    let image = leftOutImages.get(imageId);
    if (!image) {
        const width = asNumber(about?.width) ?? 0;
        const height = asNumber(about?.height) ?? 0;
        const box = h("div", "left-out-image", h("span", "spinner"));
        box.setAttribute("role", "img");
        box.setAttribute("aria-label", "Loading image");
        image = {
            block,
            mimeType: asString(block.mimeType) ?? "",
            size: width > 0 && height > 0 ? { width, height } : undefined,
            box,
            failed: false,
        };
        reserveSize(box, image.size ?? { width: 320, height: 200 });
        leftOutImages.set(imageId, image);
        leftOutIds.set(box, imageId);
        observeNear(box);
    }
    return image.box;
}

function observeNear(box: HTMLElement): void {
    nearObserver ??= new IntersectionObserver(
        (entries) => {
            for (const entry of entries) {
                const imageId = leftOutIds.get(entry.target);
                if (imageId && entry.isIntersecting) {
                    nearImages.add(imageId);
                } else if (imageId) {
                    nearImages.delete(imageId);
                }
            }
            postNearSoon();
        },
        { root: document.getElementById("transcript"), rootMargin: `${nearDistance}px 0px` },
    );
    nearObserver.observe(box);
}

function postNearSoon(): void {
    if (!postsNearSoon) {
        postsNearSoon = true;
        setTimeout(postNear, nearWait);
    }
}

// The nearest to the middle of the screen first.
function postNear(): void {
    postsNearSoon = false;
    const middle = window.innerHeight / 2;
    const distance = (imageId: string) => {
        const rect = leftOutImages.get(imageId)?.box.getBoundingClientRect();
        return rect ? Math.max(rect.top - middle, middle - rect.bottom, 0) : 0;
    };
    const imageIds = [...nearImages].sort((a, b) => distance(a) - distance(b));
    if (JSON.stringify(imageIds) !== postedNear) {
        postedNear = JSON.stringify(imageIds);
        post({ type: "imagesNear", imageIds });
    }
}

function forgetNear(image: LeftOutImage, imageId: string): void {
    nearObserver?.unobserve(image.box);
    nearImages.delete(imageId);
    postNearSoon();
}

export function sessionImageLoaded(imageId: string, data: string): void {
    const image = leftOutImages.get(imageId);
    if (!image) {
        return;
    }
    leftOutImages.delete(imageId);
    forgetNear(image, imageId);
    image.block.data = data;
    const drawn = acpImage(image.block, data, image.mimeType);
    if (image.size && drawn instanceof HTMLImageElement) {
        // Holds the box's place until the image has its own size, which can differ, as when it's turned.
        reserveSize(drawn, image.size);
        drawn.addEventListener("load", () => drawn.removeAttribute("style"), { once: true });
    }
    image.box.replaceWith(drawn);
}

export function sessionImageFailed(imageId: string): void {
    const image = leftOutImages.get(imageId);
    if (image && !image.failed) {
        image.failed = true;
        forgetNear(image, imageId);
        image.box.setAttribute("aria-label", "Image that isn't available anymore");
        image.box.replaceChildren("This image isn't available anymore.");
    }
}

interface RemoteImage {
    state: "loading" | "loaded" | "failed";
    objectURL?: string;
    data?: string;
    mimeType?: string;
    message?: string;
    // The newest item there was when it was asked for.
    newestItem: number;
}

// An image from outside the session: a URL on the web, or a file on the session's runner, such as a
// screenshot the agent saved. `recency` is that of the item naming it.
interface Source {
    kind: "web" | "runner";
    location: string;
    alt: string;
    recency: number;
}

// Every time each image was loaded, the oldest first. An agent can save a file again, so an item newer
// than the last load needs its own, while older ones keep the picture they showed.
const remoteImages = new Map<string, RemoteImage[]>();
const pendingRequests = new Map<string, { image: RemoteImage; sourceKey: string }>();
const placeholderSources = new WeakMap<Element, Source>();
let trustedHosts = new Set<string>();
let runner = { name: "", trusted: false };
let nextRequest = 1;

function key(source: Source): string {
    return `${source.kind}:${source.location}`;
}

function imageFor(source: Source): RemoteImage | undefined {
    return remoteImages.get(key(source))?.find((image) => image.newestItem >= source.recency);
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
    let image = imageFor(source);
    if (image && image.state !== "failed") {
        return;
    }
    if (image) {
        image.state = "loading";
    } else {
        image = { state: "loading", newestItem: newestItemKey() };
        remoteImages.set(sourceKey, [...(remoteImages.get(sourceKey) ?? []), image]);
    }
    const requestId = `img_${nextRequest++}`;
    pendingRequests.set(requestId, { image, sourceKey });
    if (source.kind === "web") {
        post({ type: "loadImage", requestId, url: source.location });
    } else {
        post({ type: "loadRunnerImage", requestId, path: source.location });
    }
    refreshPlaceholders(image, sourceKey);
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
    const image = imageFor(source);
    const { height } = element.getBoundingClientRect();
    element.replaceChildren();
    if (image?.state === "loaded" && image.objectURL) {
        const img = h("img", "content-image");
        img.src = image.objectURL;
        img.alt = source.alt;
        img.title = source.location;
        previewable(img, image.data ?? "", image.mimeType ?? "", fileName(source.location));
        if (height > 0) {
            // An image has no height until it's decoded. Without this, the end would move up and back
            // down, which the list takes for a person scrolling away from it.
            element.style.minHeight = `${height}px`;
            const release = () => element.style.removeProperty("min-height");
            img.addEventListener("load", release, { once: true });
            img.addEventListener("error", release, { once: true });
        }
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
    if (image?.state === "loading") {
        element.append(h("div", "remote-image-note", "Loading…"));
        return;
    }
    if (image?.state === "failed") {
        element.append(h("div", "remote-image-note", image.message ?? "The image couldn't be loaded."));
    }
    const load = h("button", "image-button", image?.state === "failed" ? "Try again" : "Load image");
    load.type = "button";
    load.addEventListener("click", () => requestImage(source));
    element.append(h("div", "remote-image-actions", load, trustButton(source)));
}

function refreshPlaceholders(image: RemoteImage, sourceKey: string): void {
    for (const element of document.querySelectorAll<HTMLElement>(".remote-image")) {
        const source = placeholderSources.get(element);
        if (source && key(source) === sourceKey && imageFor(source) === image) {
            fillPlaceholder(element, source);
        }
    }
}

function placeholder(source: Source, trusted: boolean): HTMLElement {
    const element = h("div", "remote-image");
    placeholderSources.set(element, source);
    // Choosing to load an image file covers its later versions too.
    if (!imageFor(source) && (trusted || remoteImages.has(key(source)))) {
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

export function markdownImage(url: string, alt: string, recency: number): HTMLElement {
    const path = runnerImagePath(url);
    if (path) {
        return runnerImage(path, recency, alt);
    }
    const parsed = httpsURL(url);
    // An image on the web is fetched once, so agent output can't send a request each time it names one.
    return placeholder({ kind: "web", location: url, alt, recency: 0 }, parsed !== undefined && trustedHosts.has(parsed.hostname));
}

// An image file on the session's runner, which the app reads with `files/read` once a person chooses
// to, or at once from a runner they trust.
export function runnerImage(path: string, recency: number, alt = ""): HTMLElement {
    return placeholder({ kind: "runner", location: path, alt, recency }, runner.trusted);
}

export function setTrustedImageHosts(hosts: string[]): void {
    trustedHosts = new Set(hosts);
}

export function setRunner(name: string, trusted: boolean): void {
    runner = { name, trusted };
}

export function imageLoaded(requestId: string, data: string, mimeType: string): void {
    const request = pendingRequests.get(requestId);
    if (!request) {
        return;
    }
    pendingRequests.delete(requestId);
    const { image, sourceKey } = request;
    // A file that hasn't changed since is kept once.
    const same = remoteImages.get(sourceKey)?.find((other) => other.objectURL && other.data === data);
    const loaded = same?.objectURL ?? imageURL(data, mimeType);
    if (loaded) {
        allURLs.add(loaded);
        Object.assign(image, { state: "loaded", objectURL: loaded, data: same?.data ?? data, mimeType });
    } else {
        Object.assign(image, { state: "failed", message: "The image isn't a PNG, JPEG, GIF, or WebP." });
    }
    refreshPlaceholders(image, sourceKey);
}

export function imageFailed(requestId: string, message: string): void {
    const request = pendingRequests.get(requestId);
    if (!request) {
        return;
    }
    pendingRequests.delete(requestId);
    Object.assign(request.image, { state: "failed", message });
    refreshPlaceholders(request.image, request.sourceKey);
}

export function releaseImages(): void {
    for (const url of allURLs) {
        URL.revokeObjectURL(url);
    }
    allURLs.clear();
    remoteImages.clear();
    pendingRequests.clear();
    nearObserver?.disconnect();
    leftOutImages.clear();
    nearImages.clear();
    postedNear = "[]";
}
