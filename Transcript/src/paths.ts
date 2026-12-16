import { post } from "./bridge.ts";
import { h } from "./dom.ts";

// Paths in a session, which a person can preview, open, or save through the app. The page never reads
// a file itself: choosing a path asks the app for its menu, and the app reads the file from the runner
// only once a person picks an action from it (§10 of the plan).

const imagePath = /\.(png|jpe?g|gif|webp)$/i;
const pathCharacters = /^[\w.@+~%,=-]+$/;
// A name with no folder in front is a file only with an extension that's rarely anything else, so
// code such as `console.log` or `JSON.parse` stays code.
const fileExtensions = new Set(
    "md markdown txt pdf png jpg jpeg gif webp svg heic json csv tsv html htm xml zip tar gz tgz dmg pkg mov mp4 m4a mp3 wav xlsx docx pptx key pages numbers yml yaml toml swift go ts tsx js mjs py rb rs sh c h cpp hpp java kt sql patch diff".split(
        " ",
    ),
);

export function isImagePath(path: string): boolean {
    return imagePath.test(path);
}

export function pathFromFileURL(href: string): string | undefined {
    try {
        const url = new URL(href);
        if (url.protocol !== "file:" || (url.hostname !== "" && url.hostname !== "localhost")) {
            return undefined;
        }
        return decodeURIComponent(url.pathname);
    } catch {
        return undefined;
    }
}

function withoutLineSuffix(text: string): string {
    return text.replace(/:\d+(?::\d+)?$/, "");
}

// The path in an inline code span that's nothing but a path, such as `build/report.pdf`, `/tmp/a.png`,
// or `Sources/App.swift:12`.
export function pathInCode(code: string): string | undefined {
    const text = code.trim();
    if (text.startsWith("file:")) {
        return pathFromFileURL(text);
    }
    const path = withoutLineSuffix(text);
    const parts = path.split("/");
    const absolute = path.startsWith("/");
    const names = absolute ? parts.slice(1) : parts;
    if (names.length === 0 || names.some((name) => name === "" || !pathCharacters.test(name))) {
        return undefined;
    }
    if (absolute) {
        return path;
    }
    if (path.startsWith("~") || path.startsWith("-")) {
        return undefined;
    }
    const extension = /\.([A-Za-z][A-Za-z0-9]{0,7})$/.exec(path)?.[1]?.toLowerCase();
    if (!extension) {
        return undefined;
    }
    return names.length > 1 || fileExtensions.has(extension) ? path : undefined;
}

// Absolute paths in running text with at least two names, such as /Users/me/build/report.pdf. A path
// inside a URL, or after a word, isn't one.
const textPath = /(?<![\w/.:~-])\/(?:[\w.@+~%,=-]+\/)+[\w@+~%,=-][\w.@+~%,=-]*/g;

export type TextPart = string | { path: string };

export function pathsInText(text: string): TextPart[] {
    const parts: TextPart[] = [];
    let last = 0;
    for (const match of text.matchAll(textPath)) {
        // A sentence's full stop or a trailing comma isn't part of the path.
        const path = match[0].replace(/[.,]+$/, "");
        const start = match.index;
        if (start > last) {
            parts.push(text.slice(last, start));
        }
        parts.push({ path });
        last = start + path.length;
    }
    if (last < text.length) {
        parts.push(text.slice(last));
    }
    return parts;
}

function showMenu(element: HTMLElement, path: string, x: number, y: number): void {
    post({ type: "fileMenu", path, x, y });
    element.focus();
}

export function pathElement(path: string, label: string, className = "file-path"): HTMLElement {
    const element = h("span", className, label);
    element.title = path;
    element.tabIndex = 0;
    element.setAttribute("role", "button");
    element.addEventListener("click", (event) => {
        event.preventDefault();
        showMenu(element, path, event.clientX, event.clientY);
    });
    element.addEventListener("keydown", (event) => {
        if (event.key === "Enter" || event.key === " ") {
            event.preventDefault();
            const box = element.getBoundingClientRect();
            showMenu(element, path, box.left, box.bottom);
        }
    });
    return element;
}
