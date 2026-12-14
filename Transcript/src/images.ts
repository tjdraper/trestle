import { post } from "./bridge.ts";
import { h } from "./dom.ts";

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
    return image;
}

interface RemoteImage {
    state: "waiting" | "loading" | "loaded" | "failed";
    objectURL?: string;
    message?: string;
}

const remoteImages = new Map<string, RemoteImage>();
const pendingRequests = new Map<string, string>();
const placeholderURLs = new WeakMap<Element, { url: string; alt: string }>();
let trustedHosts = new Set<string>();
let nextRequest = 1;

function httpsURL(source: string): URL | undefined {
    try {
        const url = new URL(source);
        return url.protocol === "https:" && url.hostname ? url : undefined;
    } catch {
        return undefined;
    }
}

function requestImage(url: string): void {
    const image = remoteImages.get(url);
    if (image && (image.state === "loading" || image.state === "loaded")) {
        return;
    }
    const requestId = `img_${nextRequest++}`;
    pendingRequests.set(requestId, url);
    remoteImages.set(url, { state: "loading" });
    post({ type: "loadImage", requestId, url });
    refreshPlaceholders(url);
}

function fillPlaceholder(element: HTMLElement, url: string, alt: string): void {
    const parsed = httpsURL(url);
    const image = remoteImages.get(url) ?? { state: "waiting" };
    element.replaceChildren();
    if (image.state === "loaded" && image.objectURL) {
        const img = h("img", "content-image");
        img.src = image.objectURL;
        img.alt = alt;
        img.title = url;
        element.append(img);
        return;
    }
    const label = h("div", "remote-image-url", url);
    element.append(h("div", "remote-image-title", alt ? `Image: ${alt}` : "Image"), label);
    if (!parsed) {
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
    load.addEventListener("click", () => requestImage(url));
    const trust = h("button", "image-button", `Always load images from ${parsed.hostname}`);
    trust.type = "button";
    trust.addEventListener("click", () => {
        post({ type: "trustImageHost", host: parsed.hostname });
        trustedHosts.add(parsed.hostname);
        requestImage(url);
    });
    element.append(h("div", "remote-image-actions", load, trust));
}

function refreshPlaceholders(url: string): void {
    for (const element of document.querySelectorAll<HTMLElement>(".remote-image")) {
        const source = placeholderURLs.get(element);
        if (source?.url === url) {
            fillPlaceholder(element, source.url, source.alt);
        }
    }
}

export function markdownImage(url: string, alt: string): HTMLElement {
    const element = h("div", "remote-image");
    placeholderURLs.set(element, { url, alt });
    const parsed = httpsURL(url);
    if (parsed && trustedHosts.has(parsed.hostname) && !remoteImages.has(url)) {
        requestImage(url);
    }
    fillPlaceholder(element, url, alt);
    return element;
}

export function setTrustedImageHosts(hosts: string[]): void {
    trustedHosts = new Set(hosts);
}

export function imageLoaded(requestId: string, data: string, mimeType: string): void {
    const url = pendingRequests.get(requestId);
    if (!url) {
        return;
    }
    pendingRequests.delete(requestId);
    const loaded = objectURL(data, mimeType);
    if (loaded) {
        allURLs.add(loaded);
        remoteImages.set(url, { state: "loaded", objectURL: loaded });
    } else {
        remoteImages.set(url, { state: "failed", message: "The image isn't a PNG, JPEG, GIF, or WebP." });
    }
    refreshPlaceholders(url);
}

export function imageFailed(requestId: string, message: string): void {
    const url = pendingRequests.get(requestId);
    if (!url) {
        return;
    }
    pendingRequests.delete(requestId);
    remoteImages.set(url, { state: "failed", message });
    refreshPlaceholders(url);
}

export function releaseImages(): void {
    for (const url of allURLs) {
        URL.revokeObjectURL(url);
    }
    allURLs.clear();
    remoteImages.clear();
    pendingRequests.clear();
}
