import { imageURL } from "../imageBytes.ts";
import { asRecord, asString } from "../json.ts";

// Quick Look's page in the Linux app: one image, drawn from bytes the app passes in, under the
// transcript's content security policy (§10 of the plan). It loads nothing, and reaches the app only
// by posting messages.
//
// In, through `quickLook.receive(message)`:
// - `{type: "show", data, mimeType}`: the image's bytes in base64, drawn fitted to the window in place
//   of any before it.
// - `{type: "clear"}`: lets go of the image, once its window closes.
// - `{type: "appearance", colorScheme, properties}`: as the transcript takes it.
//
// Out, through `trestleHost.post`:
// - `{type: "ready"}`.
// - `{type: "shown", width, height}`: the image's size in its own pixels, once it's decoded.
// - `{type: "failed"}`: the bytes aren't an image it draws.
// - `{type: "close"}`: a person pressed Space or Escape.

type Outbound = { type: "ready" } | { type: "shown"; width: number; height: number } | { type: "failed" } | { type: "close" };

declare global {
    interface Window {
        quickLook?: { receive(message: unknown): void };
    }
}

function post(message: Outbound): void {
    window.trestleHost?.post(JSON.stringify(message));
}

const stage = document.getElementById("stage") as HTMLElement;
// How much past fitting, or past its real size, whichever is larger, a person can zoom in.
const deepestZoom = 16;

interface Showing {
    image: HTMLImageElement;
    url: string;
    width: number;
    height: number;
    // CSS pixels per image pixel, and where the image's top left corner is in the window.
    scale: number;
    x: number;
    y: number;
    isFitted: boolean;
}

let showing: Showing | undefined;
// Counts the images asked for, so one that finishes decoding after another was asked for, or after
// the window closed, is never drawn.
let asked = 0;

// Its real size puts one of its pixels on one of the screen's.
function realScale(): number {
    return 1 / (window.devicePixelRatio || 1);
}

// Fitted to the window, but never past its real size.
function fittedScale(shown: Showing): number {
    return Math.min(stage.clientWidth / shown.width, stage.clientHeight / shown.height, realScale());
}

// Centered along a side shorter than the window, and otherwise never leaving a gap at an edge.
function placed(position: number, size: number, room: number): number {
    return size <= room ? (room - size) / 2 : Math.min(0, Math.max(room - size, position));
}

function draw(shown: Showing): void {
    shown.x = placed(shown.x, shown.width * shown.scale, stage.clientWidth);
    shown.y = placed(shown.y, shown.height * shown.scale, stage.clientHeight);
    shown.image.style.transform = `translate(${shown.x}px, ${shown.y}px) scale(${shown.scale})`;
    shown.image.classList.toggle("magnified", shown.scale > realScale() + 1e-6);
    const canPan = shown.width * shown.scale > stage.clientWidth + 0.5 || shown.height * shown.scale > stage.clientHeight + 0.5;
    stage.classList.toggle("can-pan", canPan);
}

function fit(shown: Showing): void {
    shown.scale = fittedScale(shown);
    shown.isFitted = true;
    draw(shown);
}

// Keeps the point of the image under (pointX, pointY) where it is.
function zoom(shown: Showing, scale: number, pointX: number, pointY: number): void {
    const fitted = fittedScale(shown);
    const next = Math.min(Math.max(scale, fitted), Math.max(fitted, realScale()) * deepestZoom);
    shown.x = pointX - ((pointX - shown.x) * next) / shown.scale;
    shown.y = pointY - ((pointY - shown.y) * next) / shown.scale;
    shown.scale = next;
    shown.isFitted = Math.abs(next - fitted) < 1e-6;
    draw(shown);
}

function release(): void {
    asked++;
    if (showing) {
        URL.revokeObjectURL(showing.url);
        showing = undefined;
    }
    stage.replaceChildren();
}

function fail(): void {
    release();
    const message = document.createElement("div");
    message.className = "unavailable";
    message.textContent = "This image can’t be shown.";
    stage.replaceChildren(message);
    post({ type: "failed" });
}

function show(data: string, mimeType: string): void {
    release();
    const current = asked;
    const url = imageURL(data, mimeType);
    if (!url) {
        fail();
        return;
    }
    const image = document.createElement("img");
    image.alt = "";
    image.draggable = false;
    image.src = url;
    image.decode().then(
        () => {
            if (current !== asked || image.naturalWidth === 0 || image.naturalHeight === 0) {
                URL.revokeObjectURL(url);
                if (current === asked) {
                    fail();
                }
                return;
            }
            const shown: Showing = {
                image,
                url,
                width: image.naturalWidth,
                height: image.naturalHeight,
                scale: 1,
                x: 0,
                y: 0,
                isFitted: true,
            };
            showing = shown;
            stage.append(image);
            fit(shown);
            post({ type: "shown", width: shown.width, height: shown.height });
        },
        () => {
            URL.revokeObjectURL(url);
            if (current === asked) {
                fail();
            }
        },
    );
}

function setAppearance(message: Record<string, unknown>): void {
    const scheme = asString(message.colorScheme);
    const root = document.documentElement;
    if (scheme === "light" || scheme === "dark") {
        root.style.colorScheme = scheme;
        root.dataset.scheme = scheme;
    }
    for (const [name, value] of Object.entries(asRecord(message.properties) ?? {})) {
        if (name.startsWith("--") && typeof value === "string") {
            root.style.setProperty(name, value);
        }
    }
}

function receive(raw: unknown): void {
    const message = asRecord(raw);
    switch (asString(message?.type)) {
        case "show":
            show(asString(message?.data) ?? "", asString(message?.mimeType) ?? "");
            break;
        case "clear":
            release();
            break;
        case "appearance":
            if (message) {
                setAppearance(message);
            }
            break;
    }
}

// A pinch arrives as a wheel with Control held, in steps much smaller than a mouse wheel's.
stage.addEventListener(
    "wheel",
    (event) => {
        event.preventDefault();
        if (!showing) {
            return;
        }
        const lines = event.deltaMode === WheelEvent.DOM_DELTA_LINE ? 16 : 1;
        const sensitivity = event.ctrlKey ? 0.01 : 0.002;
        zoom(showing, showing.scale * Math.exp(-event.deltaY * lines * sensitivity), event.clientX, event.clientY);
    },
    { passive: false },
);

let pan: { pointerId: number; x: number; y: number } | undefined;

stage.addEventListener("pointerdown", (event) => {
    if (event.button !== 0 || !showing) {
        return;
    }
    pan = { pointerId: event.pointerId, x: event.clientX, y: event.clientY };
    stage.setPointerCapture(event.pointerId);
    stage.classList.add("panning");
});

stage.addEventListener("pointermove", (event) => {
    if (!pan || event.pointerId !== pan.pointerId || !showing) {
        return;
    }
    showing.x += event.clientX - pan.x;
    showing.y += event.clientY - pan.y;
    pan.x = event.clientX;
    pan.y = event.clientY;
    draw(showing);
});

function endPan(event: PointerEvent): void {
    if (pan && event.pointerId === pan.pointerId) {
        pan = undefined;
        stage.classList.remove("panning");
    }
}

stage.addEventListener("pointerup", endPan);
stage.addEventListener("pointercancel", endPan);

stage.addEventListener("dblclick", (event) => {
    if (!showing) {
        return;
    }
    if (showing.isFitted && Math.abs(fittedScale(showing) - realScale()) > 1e-6) {
        zoom(showing, realScale(), event.clientX, event.clientY);
    } else {
        fit(showing);
    }
});

window.addEventListener("resize", () => {
    if (showing?.isFitted) {
        fit(showing);
    } else if (showing) {
        zoom(showing, showing.scale, 0, 0);
    }
});

document.addEventListener("keydown", (event) => {
    if (event.key === " " || event.key === "Escape") {
        event.preventDefault();
        post({ type: "close" });
    }
});

window.quickLook = { receive };
post({ type: "ready" });
