import fixtures from "virtual:fixtures";
import { hostile, longSession, type Notification, samplePNG, showcase, streamingChunks } from "./samples.ts";

// The dev page plays the app's part: it hands the transcript sessions, answers its bridge messages,
// and switches light and dark mode. It's built only by `npm run dev`, never into the app's bundle.

const drawnMethods = new Set([
    "session/event",
    "session/reset",
    "permission/requested",
    "permission/resolved",
    "form/requested",
    "form/resolved",
]);

interface Sample {
    name: string;
    messages: () => Notification[];
}

// Each fixture's drawn notifications, grouped by session, from the one connection that got the most of
// them, since a fixture with two devices sends each notification to both.
function fixtureSamples(): Sample[] {
    const samples: Sample[] = [];
    for (const fixture of fixtures) {
        const groups = new Map<string, Map<string, Notification[]>>();
        for (const step of fixture.exchange) {
            const message = step.message as { method?: string; params?: { sessionId?: string; lineId?: string } };
            if (step.from !== "runner" || !message.method || !drawnMethods.has(message.method)) {
                continue;
            }
            const key = message.params?.sessionId ?? `line ${message.params?.lineId ?? "?"}`;
            const byConnection = groups.get(key) ?? new Map<string, Notification[]>();
            const list = byConnection.get(step.connection) ?? [];
            list.push({ method: message.method, params: message.params });
            byConnection.set(step.connection, list);
            groups.set(key, byConnection);
        }
        for (const [key, byConnection] of groups) {
            const best = [...byConnection.values()].sort((a, b) => b.length - a.length)[0] ?? [];
            samples.push({ name: `${fixture.name} · ${key.replace(/^claude:/, "").slice(0, 8)}`, messages: () => best });
        }
    }
    return samples;
}

const samples: Sample[] = [
    { name: "Showcase", messages: showcase },
    { name: "Hostile content", messages: hostile },
    { name: "5,000 messages", messages: () => longSession(5000) },
    ...fixtureSamples(),
];

const log: unknown[] = [];

window.trestleHost = {
    post(raw: string) {
        const message = JSON.parse(raw) as { type: string; requestId?: string; url?: string };
        log.push(message);
        const output = document.getElementById("dev-log");
        if (output) {
            output.textContent = `${message.type}${message.url ? ` ${message.url}` : ""}`;
        }
        // Stands in for the app fetching the image over HTTPS once a person agreed.
        if (message.type === "loadImage" && message.requestId) {
            const requestId = message.requestId;
            setTimeout(() => {
                window.trestle?.receive({ type: "imageLoaded", requestId, data: samplePNG(), mimeType: "image/png" });
            }, 300);
        }
    },
};

function receive(message: unknown): void {
    window.trestle?.receive(message);
}

function show(sample: Sample): void {
    receive({ type: "clear" });
    receive({ type: "events", messages: sample.messages() });
}

function nextFrame(): Promise<number> {
    return new Promise((resolve) => requestAnimationFrame(resolve));
}

async function measureOpen(count: number): Promise<{ openMs: number; firstPaintMs: number }> {
    receive({ type: "clear" });
    window.trestle?.flush();
    await nextFrame();
    const messages = longSession(count);
    const start = performance.now();
    receive({ type: "events", messages });
    window.trestle?.flush();
    void document.body.offsetHeight;
    const openMs = performance.now() - start;
    await nextFrame();
    return { openMs, firstPaintMs: performance.now() - start };
}

// Scrolls from the end towards the start at a steady speed, as a fast flick does, and records how
// long each frame took.
// `worstWorkMs` is the longest the transcript took to draw a frame's scroll and lay it out, which is
// what has to fit in a frame at 120 Hz, whatever rate the browser's frames run at.
async function measureScroll(
    seconds: number,
    pixelsPerFrame: number,
): Promise<{ frames: number; worstMs: number; over: number; interval: number; worstWorkMs: number }> {
    const scroller = document.getElementById("transcript");
    if (!scroller) {
        throw new Error("No transcript");
    }
    const intervals: number[] = [];
    let worstWorkMs = 0;
    let last = await nextFrame();
    const end = last + seconds * 1000;
    while (last < end) {
        const start = performance.now();
        scroller.scrollTop -= pixelsPerFrame;
        window.trestle?.flush();
        void document.body.offsetHeight;
        worstWorkMs = Math.max(worstWorkMs, performance.now() - start);
        const now = await nextFrame();
        intervals.push(now - last);
        last = now;
    }
    return { ...summarize(intervals), worstWorkMs };
}

async function measureStreaming(): Promise<{ frames: number; worstMs: number; over: number; interval: number; worstWorkMs: number }> {
    const chunks = streamingChunks();
    const intervals: number[] = [];
    let worstWorkMs = 0;
    let last = await nextFrame();
    for (const [index, chunk] of chunks.entries()) {
        const start = performance.now();
        receive({
            type: "events",
            messages: [
                {
                    method: "session/event",
                    params: {
                        sessionId: "claude:dev",
                        position: `s:${index}`,
                        update: { sessionUpdate: "agent_message_chunk", messageId: "stream", content: { type: "text", text: chunk } },
                    },
                },
            ],
        });
        window.trestle?.flush();
        void document.body.offsetHeight;
        worstWorkMs = Math.max(worstWorkMs, performance.now() - start);
        const now = await nextFrame();
        intervals.push(now - last);
        last = now;
    }
    return { ...summarize(intervals), worstWorkMs };
}

// `interval` is the display's frame interval, as the median frame shows it, and `over` counts frames
// that took longer than one and a half of it, which is a dropped frame.
function summarize(intervals: number[]): { frames: number; worstMs: number; over: number; interval: number } {
    const sorted = [...intervals].sort((a, b) => a - b);
    const interval = sorted[Math.floor(sorted.length / 2)] ?? 0;
    return {
        frames: intervals.length,
        worstMs: sorted[sorted.length - 1] ?? 0,
        over: intervals.filter((value) => value > interval * 1.5).length,
        interval,
    };
}

declare global {
    interface Window {
        dev: {
            samples: string[];
            show(name: string): void;
            log: unknown[];
            measureOpen: typeof measureOpen;
            measureScroll: typeof measureScroll;
            measureStreaming: typeof measureStreaming;
        };
    }
}

window.dev = {
    samples: samples.map((sample) => sample.name),
    show(name) {
        const sample = samples.find((candidate) => candidate.name === name);
        if (sample) {
            show(sample);
        }
    },
    log,
    measureOpen,
    measureScroll,
    measureStreaming,
};

document.addEventListener("DOMContentLoaded", () => {
    const picker = document.getElementById("dev-sample") as HTMLSelectElement | null;
    const scheme = document.getElementById("dev-scheme") as HTMLSelectElement | null;
    for (const sample of samples) {
        const option = document.createElement("option");
        option.textContent = sample.name;
        picker?.append(option);
    }
    picker?.addEventListener("change", () => window.dev.show(picker.value));
    scheme?.addEventListener("change", () => receive({ type: "appearance", colorScheme: scheme.value }));
    const name = new URLSearchParams(location.search).get("sample");
    if (name && picker) {
        picker.value = name;
    }
    if (picker) {
        window.dev.show(picker.value);
    }
    const requested = new URLSearchParams(location.search).get("scheme");
    if (requested && scheme) {
        scheme.value = requested;
        receive({ type: "appearance", colorScheme: requested });
    }
    // For browsers no script can drive, such as Safari itself: runs the benchmark and shows the
    // results in the bar.
    if (new URLSearchParams(location.search).has("bench")) {
        void (async () => {
            const opens: string[] = [];
            for (let run = 0; run < 4; run++) {
                opens.push((await measureOpen(5000)).firstPaintMs.toFixed(0));
            }
            const scroll = await measureScroll(4, 120);
            const stream = await measureStreaming();
            const output = document.getElementById("dev-log");
            if (output) {
                output.textContent =
                    `open ${opens.join("/")} ms · scroll work ${scroll.worstWorkMs.toFixed(1)} ms, ${scroll.over} dropped of ${scroll.frames} at ${scroll.interval.toFixed(1)} ms · ` +
                    `stream work ${stream.worstWorkMs.toFixed(1)} ms, ${stream.over} dropped of ${stream.frames}`;
            }
        })();
    }
});
