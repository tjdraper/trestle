import type { Token } from "markdown-it";
import MarkdownIt from "markdown-it";
import { post } from "./bridge.ts";
import { chunkCopyButton, copyButton } from "./copy.ts";
import { checkmark, h } from "./dom.ts";
import { highlightedCode } from "./highlight.ts";
import { markdownImage, runnerImage, runnerImagePath } from "./images.ts";
import { isImagePath, pathElement, pathFromFileURL, pathInCode, pathsInText } from "./paths.ts";
import { longPress } from "./press.ts";
import { isSessionLink, labelSessionLink, sessionLinkElement } from "./sessionLinks.ts";

// Raw HTML stays text: with `html: false` markdown-it emits it as text tokens, and the tokens below are
// built into elements one by one, never through its HTML renderer.
const parser = new MarkdownIt({ html: false, linkify: true, typographer: false });
// markdown-it drops `file:` links, but here they become paths for the app's menu, never an href.
const validateLink = parser.validateLink;
parser.validateLink = (url) => /^\s*file:/i.test(url) || validateLink(url);
// A session link (spec §17) printed bare, as `trestle new` and `trestle self` print it, is a link too,
// without the punctuation of the sentence it ends.
const bareSessionLink = /^\/\/session\/[\w-]+\/[^\s<>"'`)\]]*[^\s<>"'`)\].,;:!?]/;
parser.linkify.add("trestle:", {
    validate: (text, pos) => bareSessionLink.exec(text.slice(pos))?.[0].length ?? 0,
});

const blockTags = new Set([
    "p",
    "h1",
    "h2",
    "h3",
    "h4",
    "h5",
    "h6",
    "ul",
    "ol",
    "li",
    "blockquote",
    "table",
    "thead",
    "tbody",
    "tr",
    "th",
    "td",
]);
const inlineTags = new Set(["em", "strong", "s"]);
// The app opens a `trestle:` link only as a session's tab, never doing anything else it might ask.
const linkProtocols = new Set(["http:", "https:", "mailto:", "trestle:"]);

function safeLink(href: string): string | undefined {
    try {
        const url = new URL(href);
        return linkProtocols.has(url.protocol) ? url.href : undefined;
    } catch {
        return undefined;
    }
}

export function linkElement(href: string): HTMLAnchorElement {
    const link = h("a", "link");
    link.href = href;
    link.title = href;
    // Links open in the person's browser through the app, never in the web view (§10 of the plan).
    link.addEventListener("click", (event) => {
        event.preventDefault();
        post({ type: "openLink", url: href });
    });
    return link;
}

// Whether code blocks start wrapped, from the app's setting. A person's toggle on one block flips it
// from that, and is kept by its code, so the block keeps it when the list draws it again.
let wrapsCode = false;
const toggledCode = new Set<string>();

export function setWrapsCode(wraps: boolean): void {
    if (wraps === wrapsCode) {
        return;
    }
    wrapsCode = wraps;
    toggledCode.clear();
    for (const block of document.querySelectorAll<HTMLElement>(".code-block")) {
        block.dispatchEvent(new Event("wrapdefault"));
    }
}

function wrapButton(block: HTMLElement, text: string): HTMLButtonElement {
    const button = h("button", "wrap-button", checkmark("wrap-check"), "Wrap");
    button.type = "button";
    const show = () => {
        const wrapped = wrapsCode !== toggledCode.has(text);
        block.classList.toggle("wrapped", wrapped);
        button.setAttribute("aria-pressed", String(wrapped));
        button.title = wrapped ? "Don't wrap lines" : "Wrap lines";
    };
    button.addEventListener("click", (event) => {
        event.stopPropagation();
        if (!toggledCode.delete(text)) {
            toggledCode.add(text);
        }
        show();
    });
    block.addEventListener("wrapdefault", show);
    show();
    return button;
}

// Splits highlighted code into one element per line, cloning the highlight's spans where a line
// break falls inside one. Each line keeps its line feed, so selecting lines copies them as lines,
// and carries its number for the gutter, which CSS draws where it can't be selected or copied.
function codeLines(code: Node): HTMLElement[] {
    const lines: HTMLElement[] = [];
    let line = h("span", "code-line");
    const walk = (node: Node, wrap: (inner: Node) => Node): void => {
        if (node.nodeType === Node.TEXT_NODE) {
            (node.textContent ?? "").split("\n").forEach((part, index) => {
                if (index > 0) {
                    line.append("\n");
                    lines.push(line);
                    line = h("span", "code-line");
                }
                if (part) {
                    line.append(wrap(document.createTextNode(part)));
                }
            });
            return;
        }
        for (const child of [...node.childNodes]) {
            walk(child, (inner) => {
                const outer = node.cloneNode(false);
                outer.appendChild(inner);
                return wrap(outer);
            });
        }
    };
    if (code.nodeType === Node.TEXT_NODE) {
        walk(code, (inner) => inner);
    } else {
        for (const child of [...code.childNodes]) {
            walk(child, (inner) => inner);
        }
    }
    lines.push(line);
    lines.forEach((element, index) => {
        element.dataset.line = String(index + 1);
    });
    return lines;
}

export function codeBlock(code: string, language: string | undefined, label?: string): HTMLElement {
    const text = code.endsWith("\n") ? code.slice(0, -1) : code;
    const lines = codeLines(highlightedCode(text, language));
    const pre = h("pre", "code", h("code", undefined, ...lines));
    // Wide enough for the last line's number and a gap before the code.
    pre.style.setProperty("--gutter", `${String(lines.length).length + 2}ch`);
    const header = h("div", "code-header", h("span", "code-label", label ?? language ?? ""));
    const block = h("div", "code-block", header, pre);
    header.append(
        wrapButton(block, text),
        copyButton("Copy code", () => text, "Copy Code"),
    );
    return block;
}

// A link's target that names a file on the runner: a `file:` URL, or a path with no scheme, relative
// to the session's folder unless it's absolute.
function linkedPath(href: string): string | undefined {
    if (href.startsWith("file:")) {
        return pathFromFileURL(href);
    }
    if (href === "" || href.startsWith("#") || /^[a-z][a-z0-9+.-]*:|^\/\//i.test(href)) {
        return undefined;
    }
    try {
        return decodeURI(href);
    } catch {
        return undefined;
    }
}

function appendText(parent: Node, text: string, imagePaths: Set<string>): void {
    for (const part of pathsInText(text)) {
        if (typeof part === "string") {
            parent.appendChild(document.createTextNode(part));
        } else {
            parent.appendChild(pathElement(part.path, part.path));
            if (isImagePath(part.path)) {
                imagePaths.add(part.path);
            }
        }
    }
}

// Appends the inline tokens, and returns the image files they name on the runner, each to show after
// the block as an image a person can load.
function appendInline(parent: Node, tokens: Token[], recency: number): Set<string> {
    const stack: Node[] = [parent];
    const top = () => stack[stack.length - 1] ?? parent;
    const imagePaths = new Set<string>();
    let linkDepth = 0;
    let sessionLink: { card: HTMLAnchorElement; label: HTMLElement; isBare: boolean } | undefined;
    for (const token of tokens) {
        switch (token.type) {
            case "text":
                if (linkDepth > 0) {
                    top().appendChild(document.createTextNode(token.content));
                } else {
                    appendText(top(), token.content, imagePaths);
                }
                break;
            case "softbreak":
                top().appendChild(document.createTextNode("\n"));
                break;
            case "hardbreak":
                top().appendChild(document.createElement("br"));
                break;
            case "code_inline": {
                // Agents often put a link they hand the person in backticks.
                const link = linkDepth > 0 ? undefined : safeLink(token.content.trim());
                if (link && isSessionLink(link)) {
                    const { card, label } = sessionLinkElement(link, () => post({ type: "openLink", url: link }));
                    labelSessionLink(card, label, true);
                    top().appendChild(card);
                    break;
                }
                const path = linkDepth > 0 ? undefined : pathInCode(token.content);
                top().appendChild(
                    path ? pathElement(path, token.content, "inline-code file-path") : h("code", "inline-code", token.content),
                );
                if (path && isImagePath(path)) {
                    imagePaths.add(path);
                }
                break;
            }
            case "html_inline":
                top().appendChild(document.createTextNode(token.content));
                break;
            case "image": {
                const source = String(token.attrGet("src") ?? "");
                top().appendChild(markdownImage(source, token.content, recency));
                break;
            }
            case "link_open": {
                const raw = String(token.attrGet("href") ?? "");
                const href = safeLink(raw);
                if (href && isSessionLink(href)) {
                    const { card, label } = sessionLinkElement(href, () => post({ type: "openLink", url: href }));
                    sessionLink = { card, label, isBare: token.markup === "linkify" || token.markup === "autolink" };
                    top().appendChild(card);
                    stack.push(label);
                    linkDepth++;
                    break;
                }
                const path = href ? undefined : linkedPath(raw);
                const element = href ? linkElement(href) : path ? pathElement(path, "") : h("span", "unsafe-link");
                if (path && isImagePath(path)) {
                    imagePaths.add(path);
                }
                top().appendChild(element);
                stack.push(element);
                linkDepth++;
                break;
            }
            case "link_close":
                if (stack.length > 1) {
                    stack.pop();
                }
                if (sessionLink) {
                    labelSessionLink(sessionLink.card, sessionLink.label, sessionLink.isBare);
                    sessionLink = undefined;
                }
                linkDepth = Math.max(0, linkDepth - 1);
                break;
            default:
                if (token.nesting === 1) {
                    const element = document.createElement(inlineTags.has(token.tag) ? token.tag : "span");
                    top().appendChild(element);
                    stack.push(element);
                } else if (token.nesting === -1 && stack.length > 1) {
                    stack.pop();
                } else if (token.content) {
                    top().appendChild(document.createTextNode(token.content));
                }
        }
    }
    return imagePaths;
}

// The runner's image files a Markdown image in the message already shows, so a path naming one in its
// text doesn't show it again.
function shownImages(tokens: Token[]): Set<string> {
    const paths = new Set<string>();
    for (const token of tokens) {
        for (const child of token.children ?? []) {
            const path = child.type === "image" ? runnerImagePath(String(child.attrGet("src") ?? "")) : undefined;
            if (path) {
                paths.add(path);
            }
        }
    }
    return paths;
}

function appendBlocks(parent: Node, tokens: Token[], shown: Set<string>, recency: number): void {
    const stack: Node[] = [parent];
    const top = () => stack[stack.length - 1] ?? parent;
    for (const token of tokens) {
        switch (token.type) {
            case "inline":
                for (const path of appendInline(top(), token.children ?? [], recency)) {
                    if (!shown.has(path)) {
                        top().appendChild(runnerImage(path, recency));
                    }
                }
                break;
            case "fence":
                top().appendChild(codeBlock(token.content, token.info.trim().split(/\s+/)[0] || undefined));
                break;
            case "code_block":
                top().appendChild(codeBlock(token.content, undefined));
                break;
            case "html_block":
                top().appendChild(h("p", undefined, token.content.trimEnd()));
                break;
            case "hr":
                top().appendChild(document.createElement("hr"));
                break;
            default:
                if (token.nesting === 1) {
                    const element = document.createElement(blockTags.has(token.tag) ? token.tag : "div");
                    if (token.type === "ordered_list_open") {
                        const start = Number(token.attrGet("start") ?? 1);
                        if (Number.isInteger(start) && start !== 1) {
                            (element as HTMLOListElement).start = start;
                        }
                    }
                    const align = /text-align:(left|center|right)/.exec(String(token.attrGet("style") ?? ""))?.[1];
                    if (align) {
                        element.classList.add(`align-${align}`);
                    }
                    if (token.type === "table_open") {
                        const wrapper = h("div", "table-scroll", element);
                        top().appendChild(wrapper);
                    } else {
                        top().appendChild(element);
                    }
                    stack.push(element);
                } else if (token.nesting === -1 && stack.length > 1) {
                    stack.pop();
                }
        }
    }
}

// Blocks a person may want to copy on their own. A code block has its own copy button.
const copyableBlocks = new Set(["paragraph_open", "bullet_list_open", "ordered_list_open", "blockquote_open", "table_open"]);

interface SourceBlock {
    // The block's kind and source, which stay the same while a streaming reply grows past it.
    key: string;
    tokens: Token[];
    source: string;
}

function sourceBlocks(source: string, tokens: Token[]): SourceBlock[] {
    const lines = source.split("\n");
    const blocks: SourceBlock[] = [];
    let current: Token[] = [];
    for (const token of tokens) {
        current.push(token);
        if (token.level === 0 && token.nesting !== 1) {
            const map = current[0]?.map;
            const text = map ? lines.slice(map[0], map[1]).join("\n") : current.map((t) => t.content).join("");
            blocks.push({ key: `${current[0]?.type}:${text}`, tokens: current, source: text.trim() });
            current = [];
        }
    }
    return blocks;
}

let pressedBlock: HTMLElement | undefined;
// While text is selected, iPad and iPhone hold back the end of a tap, so it looks like a held touch.
let touchedWithSelection = false;

function hidePressedBlock(): void {
    pressedBlock?.classList.remove("pressed");
    pressedBlock = undefined;
}

// WebKit on iPad and iPhone leaves `:hover` on whatever was last touched, so the styles need to know
// when the pointer is a finger or a pencil, and an iPad can switch to a trackpad at any time.
function notePointer(event: PointerEvent): void {
    const pointer = event.pointerType === "mouse" ? "mouse" : "touch";
    if (document.documentElement.dataset.pointer !== pointer) {
        document.documentElement.dataset.pointer = pointer;
    }
    // A drag can end without a pointerup here, such as when a link is dragged out of the window.
    if (event.buttons === 0) {
        endMouseDrag();
    }
}

// A chunk's button stays hidden while the mouse is held down, so it never meets a selection dragged
// into the margin.
function endMouseDrag(): void {
    delete document.documentElement.dataset.mouseDown;
}

document.addEventListener("pointerover", notePointer, { capture: true, passive: true });

// The next touch anywhere but on the button itself hides it, since it covers the block's text. A
// touch on plain text sends no click there, so this can't wait for one.
document.addEventListener(
    "pointerdown",
    (event) => {
        notePointer(event);
        touchedWithSelection = document.getSelection()?.isCollapsed === false;
        const button = pressedBlock?.querySelector(":scope > .copy-button");
        if (!(event.target instanceof Node && button?.contains(event.target))) {
            hidePressedBlock();
        }
        const onButton = event.target instanceof Element && event.target.closest(".copy-button");
        if (event.pointerType === "mouse" && !onButton) {
            document.documentElement.dataset.mouseDown = "";
        }
    },
    { capture: true, passive: true },
);

document.addEventListener("pointerup", endMouseDrag, { capture: true, passive: true });
document.addEventListener("pointercancel", endMouseDrag, { capture: true, passive: true });

// A copyable block shows its copy button in the margin on hover. On iPad and iPhone it shows over the
// text after a held touch, until another touch on the block or anywhere else. The touch is held for
// less time than WebKit waits before selecting text, so the button shows first.
function blockNodes(block: SourceBlock, shown: Set<string>, recency: number): Node[] {
    const fragment = document.createDocumentFragment();
    appendBlocks(fragment, block.tokens, shown, recency);
    if (!copyableBlocks.has(block.tokens[0]?.type ?? "")) {
        return [...fragment.childNodes];
    }
    const wrapper = h(
        "div",
        "markdown-block",
        fragment,
        chunkCopyButton(() => block.source),
    );
    longPress(wrapper, 350, () => {
        if (touchedWithSelection) {
            return;
        }
        hidePressedBlock();
        pressedBlock = wrapper;
        wrapper.classList.add("pressed");
    });
    return [wrapper];
}

// `recency` is that of the item the Markdown is in, which decides which version of an image file it shows.
export function renderMarkdown(source: string, recency: number): DocumentFragment {
    const fragment = document.createDocumentFragment();
    const tokens = parser.parse(source, {});
    const shown = shownImages(tokens);
    for (const block of sourceBlocks(source, tokens)) {
        fragment.append(...blockNodes(block, shown, recency));
    }
    return fragment;
}

interface Block {
    key: string;
    nodes: Node[];
}

// Draws Markdown that grows as a reply streams. Each top-level block keeps its elements while its
// source is unchanged, so an update redraws only the blocks that changed, usually the last one.
export class StreamingMarkdown {
    readonly element = h("div", "markdown");
    private blocks: Block[] = [];
    private shown = new Set<string>();
    private readonly recency: number;

    constructor(recency: number) {
        this.recency = recency;
    }

    update(source: string): void {
        const tokens = parser.parse(source, {});
        const shown = shownImages(tokens);
        // An image that streams in after a path naming it draws the blocks again, without the path's.
        if ([...shown].some((path) => !this.shown.has(path))) {
            this.blocks.splice(0).forEach((stale) => {
                for (const node of stale.nodes) {
                    node.parentNode?.removeChild(node);
                }
            });
        }
        this.shown = shown;
        const next = sourceBlocks(source, tokens);

        let index = 0;
        while (index < next.length && index < this.blocks.length && next[index]?.key === this.blocks[index]?.key) {
            index++;
        }
        for (const stale of this.blocks.splice(index)) {
            for (const node of stale.nodes) {
                node.parentNode?.removeChild(node);
            }
        }
        for (const block of next.slice(index)) {
            const nodes = blockNodes(block, shown, this.recency);
            this.element.append(...nodes);
            this.blocks.push({ key: block.key, nodes });
        }
    }
}
