import type { Token } from "markdown-it";
import MarkdownIt from "markdown-it";
import { post } from "./bridge.ts";
import { copyButton } from "./copy.ts";
import { h } from "./dom.ts";
import { highlightedCode } from "./highlight.ts";
import { markdownImage, runnerImage, runnerImagePath } from "./images.ts";
import { isImagePath, pathElement, pathFromFileURL, pathInCode, pathsInText } from "./paths.ts";

// Raw HTML stays text: with `html: false` markdown-it emits it as text tokens, and the tokens below are
// built into elements one by one, never through its HTML renderer.
const parser = new MarkdownIt({ html: false, linkify: true, typographer: false });
// markdown-it drops `file:` links, but here they become paths for the app's menu, never an href.
const validateLink = parser.validateLink;
parser.validateLink = (url) => /^\s*file:/i.test(url) || validateLink(url);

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
const linkProtocols = new Set(["http:", "https:", "mailto:"]);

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

export function codeBlock(code: string, language: string | undefined, label?: string): HTMLElement {
    const text = code.endsWith("\n") ? code.slice(0, -1) : code;
    const pre = h("pre", "code", h("code", undefined, highlightedCode(text, language)));
    const header = h(
        "div",
        "code-header",
        h("span", "code-label", label ?? language ?? ""),
        copyButton("Copy code", () => text),
    );
    return h("div", "code-block", header, pre);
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
function appendInline(parent: Node, tokens: Token[]): Set<string> {
    const stack: Node[] = [parent];
    const top = () => stack[stack.length - 1] ?? parent;
    const imagePaths = new Set<string>();
    let linkDepth = 0;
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
                top().appendChild(markdownImage(source, token.content));
                break;
            }
            case "link_open": {
                const raw = String(token.attrGet("href") ?? "");
                const href = safeLink(raw);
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

function appendBlocks(parent: Node, tokens: Token[], shown: Set<string>): void {
    const stack: Node[] = [parent];
    const top = () => stack[stack.length - 1] ?? parent;
    for (const token of tokens) {
        switch (token.type) {
            case "inline":
                for (const path of appendInline(top(), token.children ?? [])) {
                    if (!shown.has(path)) {
                        top().appendChild(runnerImage(path));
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

export function renderMarkdown(source: string): DocumentFragment {
    const fragment = document.createDocumentFragment();
    const tokens = parser.parse(source, {});
    appendBlocks(fragment, tokens, shownImages(tokens));
    return fragment;
}

interface Block {
    source: string;
    nodes: Node[];
}

// Draws Markdown that grows as a reply streams. Each top-level block keeps its elements while its
// source is unchanged, so an update redraws only the blocks that changed, usually the last one.
export class StreamingMarkdown {
    readonly element = h("div", "markdown");
    private blocks: Block[] = [];
    private shown = new Set<string>();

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
        const lines = source.split("\n");
        const next: { source: string; tokens: Token[] }[] = [];
        let current: Token[] = [];
        for (const token of tokens) {
            current.push(token);
            if (token.level === 0 && token.nesting !== 1) {
                const map = current[0]?.map;
                const text = map ? lines.slice(map[0], map[1]).join("\n") : current.map((t) => t.content).join("");
                next.push({ source: `${current[0]?.type}:${text}`, tokens: current });
                current = [];
            }
        }

        let index = 0;
        while (index < next.length && index < this.blocks.length && next[index]?.source === this.blocks[index]?.source) {
            index++;
        }
        for (const stale of this.blocks.splice(index)) {
            for (const node of stale.nodes) {
                node.parentNode?.removeChild(node);
            }
        }
        for (const block of next.slice(index)) {
            const fragment = document.createDocumentFragment();
            appendBlocks(fragment, block.tokens, shown);
            const nodes = [...fragment.childNodes];
            this.element.appendChild(fragment);
            this.blocks.push({ source: block.source, nodes });
        }
    }
}
