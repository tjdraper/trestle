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
