import type { Emitter } from "highlight.js";
import hljs from "highlight.js/lib/core";
import bash from "highlight.js/lib/languages/bash";
import c from "highlight.js/lib/languages/c";
import cpp from "highlight.js/lib/languages/cpp";
import csharp from "highlight.js/lib/languages/csharp";
import css from "highlight.js/lib/languages/css";
import diff from "highlight.js/lib/languages/diff";
import dockerfile from "highlight.js/lib/languages/dockerfile";
import go from "highlight.js/lib/languages/go";
import ini from "highlight.js/lib/languages/ini";
import java from "highlight.js/lib/languages/java";
import javascript from "highlight.js/lib/languages/javascript";
import json from "highlight.js/lib/languages/json";
import kotlin from "highlight.js/lib/languages/kotlin";
import makefile from "highlight.js/lib/languages/makefile";
import markdown from "highlight.js/lib/languages/markdown";
import objectivec from "highlight.js/lib/languages/objectivec";
import php from "highlight.js/lib/languages/php";
import python from "highlight.js/lib/languages/python";
import ruby from "highlight.js/lib/languages/ruby";
import rust from "highlight.js/lib/languages/rust";
import shell from "highlight.js/lib/languages/shell";
import sql from "highlight.js/lib/languages/sql";
import swift from "highlight.js/lib/languages/swift";
import typescript from "highlight.js/lib/languages/typescript";
import xml from "highlight.js/lib/languages/xml";
import yaml from "highlight.js/lib/languages/yaml";

// Past this, a block shows as plain text, so one huge paste can't hold up a frame.
const maxHighlightedLength = 100_000;

// Builds highlight.js's scopes as elements, in place of its HTML string, so code from a session is
// only ever text in the page.
class ElementEmitter implements Emitter {
    readonly root = document.createDocumentFragment();
    private stack: Node[] = [this.root];

    private get top(): Node {
        return this.stack[this.stack.length - 1] ?? this.root;
    }

    addText(text: string): void {
        if (text) {
            this.top.appendChild(document.createTextNode(text));
        }
    }

    startScope(name: string): void {
        this.openNode(name);
    }

    endScope(): void {
        this.closeNode();
    }

    // highlight.js calls these two directly, though its types only list the scope methods.
    openNode(name: string): void {
        const span = document.createElement("span");
        span.className = name
            .split(".")
            .map((part, index) => (index === 0 ? `hl-${part}` : `${part}${"_".repeat(index)}`))
            .join(" ");
        this.top.appendChild(span);
        this.stack.push(span);
    }

    closeNode(): void {
        if (this.stack.length > 1) {
            this.stack.pop();
        }
    }

    __addSublanguage(emitter: Emitter, subLanguageName: string): void {
        if (!(emitter instanceof ElementEmitter)) {
            return;
        }
        const span = document.createElement("span");
        if (subLanguageName) {
            span.className = `language-${subLanguageName}`;
        }
        span.appendChild(emitter.root);
        this.top.appendChild(span);
    }

    finalize(): void {}

    toHTML(): string {
        return "";
    }
}

const languages = {
    bash,
    c,
    cpp,
    csharp,
    css,
    diff,
    dockerfile,
    go,
    ini,
    java,
    javascript,
    json,
    kotlin,
    makefile,
    markdown,
    objectivec,
    php,
    python,
    ruby,
    rust,
    shell,
    sql,
    swift,
    typescript,
    xml,
    yaml,
};
for (const [name, language] of Object.entries(languages)) {
    hljs.registerLanguage(name, language);
}
hljs.configure({ __emitter: ElementEmitter });

// highlight.js compiles a grammar the first time it's used, which takes several milliseconds for a
// large one such as TypeScript's, enough to drop a frame while a reply streams. Compiling them one task
// at a time after the page loads keeps each task short.
export function compileGrammars(): void {
    const names = Object.keys(languages);
    const next = () => {
        const name = names.shift();
        if (name) {
            hljs.highlight("", { language: name });
            setTimeout(next, 0);
        }
    };
    setTimeout(next, 0);
}

// Returns the highlighted code, or plain text when the language is unknown or the code too long.
// Guessing a language is slow and often wrong, so a block without one isn't highlighted.
export function highlightedCode(code: string, language: string | undefined): Node {
    if (!language || code.length > maxHighlightedLength || !hljs.getLanguage(language)) {
        return document.createTextNode(code);
    }
    try {
        const result = hljs.highlight(code, { language, ignoreIllegals: true });
        if (result._emitter instanceof ElementEmitter) {
            return result._emitter.root;
        }
    } catch {
        // A grammar that throws on odd input leaves the code plain.
    }
    return document.createTextNode(code);
}

const extensions: Record<string, string> = {
    c: "c",
    cc: "cpp",
    cpp: "cpp",
    cs: "csharp",
    css: "css",
    go: "go",
    h: "c",
    hpp: "cpp",
    html: "xml",
    java: "java",
    js: "javascript",
    json: "json",
    jsx: "javascript",
    kt: "kotlin",
    m: "objectivec",
    md: "markdown",
    mjs: "javascript",
    php: "php",
    py: "python",
    qml: "javascript",
    rb: "ruby",
    rs: "rust",
    sh: "bash",
    sql: "sql",
    swift: "swift",
    toml: "ini",
    ts: "typescript",
    tsx: "typescript",
    xml: "xml",
    yaml: "yaml",
    yml: "yaml",
};

export function languageForPath(path: string): string | undefined {
    const name = path.split("/").pop() ?? "";
    if (name === "Dockerfile") {
        return "dockerfile";
    }
    if (name === "Makefile") {
        return "makefile";
    }
    const extension = name.includes(".") ? name.split(".").pop()?.toLowerCase() : undefined;
    return extension ? extensions[extension] : undefined;
}
