// The bridge between the transcript and the app that embeds it. The app calls `trestle.receive` with
// one message at a time, through `evaluateJavaScript` on Apple devices and `runJavaScript` in Qt.
// The transcript posts out through WebKit's `trestle` message handler, or through a `trestleHost`
// object the app injects, as the Linux app does over Qt WebChannel.
//
// Nothing that answers a permission request or a form ever crosses it (§10 of the plan): the
// transcript only draws the record of them, and the app answers them in its own interface.

export type Outbound =
    | { type: "ready" }
    | { type: "copy"; text: string }
    | { type: "openLink"; url: string }
    | { type: "watchSessionLink"; url: string }
    | { type: "loadImage"; requestId: string; url: string }
    | { type: "trustImageHost"; host: string }
    | { type: "loadRunnerImage"; requestId: string; path: string }
    | { type: "trustRunnerImages" }
    | { type: "fileMenu"; path: string; x: number; y: number }
    | { type: "previewImage"; data: string; mimeType: string; name: string }
    | { type: "imageMenu"; data: string; mimeType: string; name: string; x: number; y: number }
    | { type: "imagesNear"; imageIds: string[] }
    | { type: "loadingNear"; place: "top" | "gap" | null }
    | { type: "scrolled"; atEnd: boolean }
    | { type: "painted" };

interface MessageHandler {
    postMessage(message: unknown): void;
}

declare global {
    interface Window {
        trestle?: { receive(message: unknown): void; flush(): void };
        trestleHost?: { post(message: string): void };
        webkit?: { messageHandlers?: { trestle?: MessageHandler } };
    }
}

export function post(message: Outbound): void {
    const handler = window.webkit?.messageHandlers?.trestle;
    if (handler) {
        handler.postMessage(message);
        return;
    }
    window.trestleHost?.post(JSON.stringify(message));
}
