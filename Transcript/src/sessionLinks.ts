import { post } from "./bridge.ts";
import { h } from "./dom.ts";

// A link to another session (spec §17) draws as a card with the session's title and status, which
// only the app knows, so it asks for them once per link and sends them again as they change.

export type SessionLinkTone = "working" | "needsYou" | "problem" | "unread" | "idle" | "missing";

interface SessionLinkInfo {
    title: string;
    status: string;
    tone: SessionLinkTone;
}

const tones = new Set<string>(["working", "needsYou", "problem", "unread", "idle", "missing"]);
const known = new Map<string, SessionLinkInfo>();
const asked = new Set<string>();

export function isSessionLink(href: string): boolean {
    return /^trestle:\/\/session\//i.test(href);
}

// The card, and a detached element for a Markdown link's own label, which `labelSessionLink` shows
// until the app names the session.
export function sessionLinkElement(href: string, onOpen: () => void): { card: HTMLAnchorElement; label: HTMLElement } {
    const title = h("span", "session-link-title", "Session");
    const status = h("span", "session-link-status");
    const card = h("a", "session-link", title, h("span", "session-link-footer", h("span", "session-link-dot"), status));
    card.href = href;
    card.title = href;
    card.dataset.url = href;
    card.addEventListener("click", (event) => {
        event.preventDefault();
        onOpen();
    });
    const info = known.get(href);
    if (info) {
        show(card, info);
    } else {
        card.dataset.tone = "idle";
        status.textContent = "Trestle session";
        if (!asked.has(href)) {
            asked.add(href);
            post({ type: "watchSessionLink", url: href });
        }
    }
    return { card, label: h("span") };
}

// A bare link's label is the link itself, which the card shows only in its tooltip.
export function labelSessionLink(card: HTMLAnchorElement, label: HTMLElement, isBare: boolean): void {
    const title = card.querySelector(".session-link-title");
    const text = label.textContent?.trim();
    if (title && !isBare && text && !known.has(card.dataset.url ?? "")) {
        title.textContent = text;
    }
}

export function sessionLinkChanged(url: string, title: string, status: string, tone: string): void {
    const info: SessionLinkInfo = { title, status, tone: tones.has(tone) ? (tone as SessionLinkTone) : "idle" };
    known.set(url, info);
    for (const card of document.querySelectorAll<HTMLAnchorElement>("a.session-link")) {
        if (card.dataset.url === url) {
            show(card, info);
        }
    }
}

function show(card: HTMLAnchorElement, info: SessionLinkInfo): void {
    card.dataset.tone = info.tone;
    const title = card.querySelector(".session-link-title");
    const status = card.querySelector(".session-link-status");
    if (title) {
        title.textContent = info.title;
    }
    if (status) {
        status.textContent = info.status;
    }
}
