import { post } from "./bridge.ts";
import { h } from "./dom.ts";

// The app writes to the clipboard, since a web view's clipboard access depends on the platform and
// needs a person's gesture the bridge can't prove.
export function copyButton(label: string, text: () => string): HTMLButtonElement {
    const button = h("button", "copy-button", "Copy");
    button.type = "button";
    button.title = label;
    button.setAttribute("aria-label", label);
    button.addEventListener("click", (event) => {
        event.stopPropagation();
        post({ type: "copy", text: text() });
        button.textContent = "Copied";
        setTimeout(() => {
            button.textContent = "Copy";
        }, 1200);
    });
    return button;
}
