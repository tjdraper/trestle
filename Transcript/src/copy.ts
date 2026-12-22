import { post } from "./bridge.ts";
import { h, icon } from "./dom.ts";

// The app writes to the clipboard, since a web view's clipboard access depends on the platform and
// needs a person's gesture the bridge can't prove.
export function copyButton(label: string, text: () => string, title = "Copy"): HTMLButtonElement {
    const words = h("span", "copy-label", title);
    const button = h("button", "copy-button", words);
    button.type = "button";
    button.title = label;
    button.setAttribute("aria-label", label);
    button.addEventListener("click", (event) => {
        event.stopPropagation();
        post({ type: "copy", text: text() });
        words.textContent = "Copied";
        button.classList.add("copied");
        setTimeout(() => {
            words.textContent = title;
            button.classList.remove("copied");
        }, 1200);
    });
    return button;
}

// Carries both its forms, since an iPad can switch between touch and a trackpad at any time: an icon
// in the margin for a mouse or trackpad, and words, a big enough target for a finger, for touch.
export function chunkCopyButton(text: () => string): HTMLButtonElement {
    const button = copyButton("Copy Chunk", text, "Copy Chunk");
    button.append(icon("copy-icon", "M5.5 5.5h8v8h-8z M10.5 5.5v-3h-8v8h3"), icon("copied-icon", "M3 8.5l3.5 3.5L13 4.5"));
    return button;
}
