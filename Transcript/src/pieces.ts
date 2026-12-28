import { asArray, asRecord, asString } from "./json.ts";
import { type Item, type ItemOf, Session } from "./session.ts";

// The parts of the session that have loaded: its newest, and at most one that a person jumped to
// before the history in between arrived.

function loadingRow(place: "top" | "gap", key: number): ItemOf<"loading"> {
    return { kind: "loading", place, key, version: 0, subagent: undefined };
}

// Session items count up from 1.
const topRow = loadingRow("top", -1);
const gapRow = loadingRow("gap", -2);

function earlierSession(messages: unknown, isPartial: boolean, openedTitle: string | undefined): Session {
    const session = new Session(isPartial, openedTitle, true);
    for (const message of asArray(messages)) {
        const record = asRecord(message);
        session.apply(asString(record?.method) ?? "", record?.params);
    }
    return session;
}

export class Pieces {
    private newest = new Session();
    private jumpedTo: Session | undefined;
    private rearranged = true;
    private openedTitle: string | undefined;

    // `more` is whether the session holds something before what comes next, and `title` the one it has.
    reset(more = false, title?: string): void {
        this.openedTitle = title;
        this.newest = new Session(more, title);
        this.jumpedTo = undefined;
        this.rearranged = true;
    }

    apply(method: string, params: unknown): void {
        this.newest.apply(method, params);
    }

    // What comes just before the newest part, or before the one jumped to.
    prepend(messages: unknown, before: "newest" | "jumpedTo", more: boolean): void {
        this.rearranged = true;
        if (before === "jumpedTo") {
            this.jumpedTo?.prepend(earlierSession(messages, more, this.openedTitle));
            return;
        }
        this.newest.prepend(earlierSession(messages, more || this.jumpedTo !== undefined, this.openedTitle));
        if (!more && this.jumpedTo) {
            this.newest.prepend(this.jumpedTo);
            this.jumpedTo = undefined;
        }
    }

    // A part from further back, in place of any jumped to before. `gap` is whether something is
    // missing between it and the newest.
    jump(messages: unknown, more: boolean, gap: boolean): void {
        this.rearranged = true;
        this.jumpedTo = undefined;
        const part = earlierSession(messages, more, this.openedTitle);
        if (gap) {
            this.jumpedTo = part;
        } else {
            this.newest.prepend(part);
        }
    }

    // What to draw, what changed since it was last taken, and whether any items came or went.
    take(): { items: Item[]; changed: Set<Item>; added: boolean } {
        const parts = [this.jumpedTo, this.newest].filter((part) => part !== undefined);
        for (const part of parts) {
            part.settleNews();
        }
        const changed = new Set(parts.flatMap((part) => [...part.changed]));
        const added = this.rearranged || parts.some((part) => part.added);
        if (added) {
            this.drawn = [
                ...(parts[0]?.isPartial ? [topRow] : []),
                ...parts.flatMap((part, index) => [
                    ...(index > 0 ? [gapRow] : []),
                    ...part.items.filter((item) => !item.startsEarlier && !item.isStale),
                ]),
            ];
        }
        for (const part of parts) {
            part.changed.clear();
            part.added = false;
        }
        this.rearranged = false;
        return { items: this.drawn, changed, added };
    }

    private drawn: Item[] = [];
}
