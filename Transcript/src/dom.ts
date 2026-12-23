// Builds elements from text only. Nothing in the transcript ever sets innerHTML or an attribute from
// session content, since agent output can carry text from anywhere (§10 of the plan).

type Child = Node | string | null | undefined | false;

export function h<K extends keyof HTMLElementTagNameMap>(tag: K, className?: string, ...children: Child[]): HTMLElementTagNameMap[K] {
    const element = document.createElement(tag);
    if (className) {
        element.className = className;
    }
    for (const child of children) {
        if (child === null || child === undefined || child === false) {
            continue;
        }
        element.append(child);
    }
    return element;
}

// A 16-unit line drawing in the text's color.
export function icon(className: string, path: string): SVGSVGElement {
    const namespace = "http://www.w3.org/2000/svg";
    const svg = document.createElementNS(namespace, "svg");
    svg.setAttribute("class", className);
    svg.setAttribute("viewBox", "0 0 16 16");
    svg.setAttribute("aria-hidden", "true");
    const line = document.createElementNS(namespace, "path");
    line.setAttribute("d", path);
    svg.append(line);
    return svg;
}

export function checkmark(className: string): SVGSVGElement {
    return icon(className, "M3 8.5l3.5 3.5L13 4.5");
}
