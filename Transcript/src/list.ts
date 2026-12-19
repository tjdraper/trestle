import { post } from "./bridge.ts";
import { createView, type ItemView } from "./elements.ts";
import type { Item } from "./session.ts";

// Draws only the items near the visible part of the transcript, with spacers standing in for the
// rest, so a session of thousands of messages opens and scrolls as fast as a short one (§10 of the
// plan). Heights of items never drawn are estimates, corrected as each one is measured.

// For an item of a shape that hasn't been drawn yet.
const estimatedHeight = 96;
const overscan = 1200;
const maxCachedViews = 300;
// How close to the end counts as being at it, so a streaming reply keeps the end in view.
const endSlack = 24;
// The longest a glide goes between scroll events, in milliseconds.
const glideGap = 250;
// How long after its last scroll event a list that a person moved has come to rest, in milliseconds.
const settleGap = 100;

interface Anchor {
    key: number;
    offset: number;
}

// Items of one shape come out about as tall as each other, such as every collapsed tool call, and
// messages of about the same length.
function shape(item: Item): string {
    switch (item.kind) {
        case "message": {
            const length = item.parts.reduce((sum, part) => sum + (part.type === "text" ? part.text.length : 0), 0);
            return `message ${item.role} ${Math.round(Math.log2(length + 1))}`;
        }
        case "tool":
            return `tool ${item.status === "failed"}`;
        default:
            return item.kind;
    }
}

export class VirtualList {
    private readonly scroller: HTMLElement;
    private readonly content = document.createElement("div");
    private readonly topSpacer = document.createElement("div");
    private readonly bottomSpacer = document.createElement("div");
    private items: Item[] = [];
    private heights = new Map<number, number>();
    private readonly drawnHeights = new Map<string, { total: number; count: number }>();
    private offsets = new Float64Array(1);
    private offsetsValid = false;
    private views = new Map<number, ItemView>();
    private stale = new Set<number>();
    private rendered: Item[] = [];
    private stickToEnd = true;
    private pendingAnchor: Anchor | undefined;
    private frame = 0;
    private lastAtEnd: boolean | undefined;
    private lastScrollTop = 0;
    private lastClientHeight = 0;
    // How far down the list could scroll, and how tall what it drew was, when last looked at.
    private lastEnd = 0;
    private lastContentHeight = 0;
    // A finger is on the list. While it is, nothing moves the list but the finger.
    private touching = false;
    // On a touch screen, the list only moves up when a finger, a trackpad, or a glide from one moves
    // it. Anything else is the layout, such as the keyboard and the composer coming and going, which
    // can shrink the list and grow it again before the scroll event for it arrives. A mouse dragging a
    // scroll bar sends nothing but scroll events, so elsewhere any move up counts.
    private readonly touchScreen = window.matchMedia("(pointer: coarse)").matches;
    private movedByPersonAt = Number.NEGATIVE_INFINITY;
    // Jumped to the end, which holds until a finger, the mouse, or a key moves the list, since a
    // glide from an earlier flick can go on moving it upward after the jump.
    private jumped = false;
    // Told where to be, or given other content, so the next render sets the position whatever the list
    // is doing.
    private mustPlace = false;
    // Something other than scrolling called for a render while a person's scroll was still moving.
    private changedInMotion = false;
    private settleTimer: number | undefined;
    private onStill: (() => void) | undefined;
    // The loading row near the screen, as last told to the app.
    private loadingNear: "top" | "gap" | undefined;
    // Where the end was when the list was last past it, which is as far up as its bounce goes.
    private bounceEnd: number | undefined;
    // How much lower the items sit than their offsets say. iOS ignores a position set while the list
    // glides, so a height that turns out different above the screen goes into the room above the drawn
    // items instead, which holds what's on screen still, until the list is at rest.
    private drift = 0;
    // The position this list last set, so its own scroll event isn't taken for a person's.
    private setScrollTop: number | undefined;

    constructor(scroller: HTMLElement) {
        this.scroller = scroller;
        this.content.className = "items";
        this.topSpacer.className = "spacer";
        this.bottomSpacer.className = "spacer";
        scroller.replaceChildren(this.topSpacer, this.content, this.bottomSpacer);
        scroller.addEventListener("scroll", () => this.scrolled());
        // A wheel or trackpad turned up lets go of the end before its scroll event arrives, so the
        // next frame doesn't pull the transcript back down under the person's fingers.
        scroller.addEventListener(
            "wheel",
            (event) => {
                this.jumped = false;
                this.movedByPersonAt = performance.now();
                if (event.deltaY < 0 && this.stickToEnd && this.scroller.scrollTop > 0) {
                    this.bounceEnd = undefined;
                    this.stickToEnd = false;
                    this.pendingAnchor = undefined;
                }
            },
            { passive: true },
        );
        scroller.addEventListener(
            "touchstart",
            () => {
                this.touching = true;
                this.jumped = false;
                this.bounceEnd = undefined;
                this.stickToEnd = false;
                this.pendingAnchor = undefined;
            },
            { passive: true },
        );
        const lifted = () => {
            this.touching = false;
            this.movedByPersonAt = performance.now();
            // A tap, or a drag that ended at the end, follows the end again. One that glides on
            // decides when its scroll events stop.
            if (this.distanceFromEnd() <= endSlack) {
                this.stickToEnd = true;
                this.settleLater();
            } else if (this.onStill) {
                this.settleLater();
            }
        };
        scroller.addEventListener("touchend", lifted, { passive: true });
        scroller.addEventListener("touchcancel", lifted, { passive: true });
        scroller.addEventListener("pointerdown", () => {
            this.jumped = false;
        });
        new ResizeObserver(() => this.resized()).observe(scroller);
        // What's drawn can change height on its own, such as once an image has loaded.
        new ResizeObserver(() => {
            if (Math.abs(this.content.getBoundingClientRect().height - this.lastContentHeight) >= 0.5) {
                this.schedule();
            }
        }).observe(this.content);
    }

    setItems(items: Item[], changed: Iterable<Item>, added: boolean): void {
        this.items = items;
        for (const item of changed) {
            const view = this.views.get(item.key);
            if (view && this.rendered.includes(item)) {
                view.update();
            } else if (view) {
                this.stale.add(item.key);
            }
        }
        if (added) {
            this.offsetsValid = false;
        }
        this.schedule();
    }

    clear(): void {
        this.items = [];
        this.heights.clear();
        this.views.clear();
        this.stale.clear();
        this.rendered = [];
        this.content.replaceChildren();
        this.offsetsValid = false;
        this.stickToEnd = true;
        this.mustPlace = true;
        this.drift = 0;
        this.pendingAnchor = undefined;
        // The app forgets it too, so it hears again.
        this.loadingNear = undefined;
        this.schedule();
    }

    // Draws items that came in above the ones already there, now rather than at the next frame, so
    // no scroll event comes between finding what's being read and holding it where it is.
    insertAbove(items: Item[], changed: Iterable<Item>): void {
        if (!this.stickToEnd) {
            this.computeOffsets();
            this.pendingAnchor = this.anchorAmong(new Set(items.map((item) => item.key)));
        }
        this.setItems(items, changed, true);
        this.flush();
    }

    // The anchor to keep once only `keys` are left, since an item can merge into one further up.
    private anchorAmong(keys: Set<number>): Anchor | undefined {
        const anchor = this.currentAnchor();
        const index = this.items.findIndex((item) => item.key === anchor?.key);
        if (!anchor || index < 0) {
            return anchor;
        }
        const left = (item: Item) => item.kind !== "loading" && keys.has(item.key);
        let next = this.items.findIndex((item, at) => at >= index && left(item));
        if (next < 0) {
            next = this.items.findLastIndex((item, at) => at < index && left(item));
        }
        const item = this.items[next];
        return item ? { key: item.key, offset: anchor.offset + this.offsetOf(next) - this.offsetOf(index) } : undefined;
    }

    // Calls `then` once no person's scroll is moving the list, since setting the position stops a
    // glide where it is. At once when nothing moves.
    whenStill(then: () => void): void {
        if (!this.inMotion()) {
            then();
            return;
        }
        this.onStill = then;
        this.settleLater();
    }

    scrollToItem(index: number): void {
        const item = this.items[index];
        if (!item) {
            return;
        }
        this.jumped = false;
        this.stickToEnd = false;
        this.mustPlace = true;
        this.pendingAnchor = { key: item.key, offset: 0 };
        this.schedule();
    }

    scrollToEnd(): void {
        this.stopMomentum();
        this.jumped = true;
        this.mustPlace = true;
        this.stickToEnd = true;
        this.pendingAnchor = undefined;
        this.schedule();
    }

    // A flick on a touch screen keeps the list gliding after the finger lifts, and iOS goes on
    // moving it from where it was, undoing a jump made meanwhile. Stopping scrolling for a frame ends
    // the glide.
    private stopMomentum(): void {
        this.scroller.style.overflowY = "hidden";
        // Two frames, so a frame is drawn with scrolling stopped before it starts again.
        requestAnimationFrame(() => {
            requestAnimationFrame(() => {
                this.scroller.style.overflowY = "";
            });
        });
    }

    scrollBy(pages: number): void {
        this.jumped = false;
        this.movedByPersonAt = performance.now();
        this.scroller.scrollBy({ top: pages * this.scroller.clientHeight * 0.9 });
    }

    scrollToTop(): void {
        this.stopMomentum();
        this.jumped = false;
        this.stickToEnd = false;
        this.mustPlace = true;
        this.pendingAnchor = this.items[0] ? { key: this.items[0].key, offset: 0 } : undefined;
        this.schedule();
    }

    // Draws now rather than at the next frame, for opening a session and for the benchmark.
    flush(): void {
        if (this.frame) {
            cancelAnimationFrame(this.frame);
            this.frame = 0;
        }
        this.render();
    }

    // Lays out again, such as after the content's width changed without the scroller's.
    relayout(): void {
        this.schedule();
    }

    private schedule(): void {
        this.changedInMotion = true;
        this.renderSoon();
    }

    private renderSoon(): void {
        if (!this.frame) {
            this.frame = requestAnimationFrame(() => {
                this.frame = 0;
                this.render();
            });
        }
    }

    // A view made shorter, as when the iPhone's keyboard comes up under the composer, keeps the end
    // in view when it showed before, whatever scroll events came with the change.
    private resized(): void {
        const height = this.scroller.clientHeight;
        if (height < this.lastClientHeight && this.lastAtEnd && !this.mustPlace) {
            this.stickToEnd = true;
            this.pendingAnchor = undefined;
        }
        this.lastClientHeight = height;
        this.schedule();
    }

    private scrolled(): void {
        const top = this.scroller.scrollTop;
        const ownScroll = this.setScrollTop !== undefined && Math.abs(top - this.setScrollTop) < 1;
        this.setScrollTop = undefined;
        const movedUp = top < this.lastScrollTop - 0.5;
        this.lastScrollTop = top;
        // The end came up, such as with the keyboard and the composer going away after a prompt is
        // sent, which moves the position up with it. Nobody scrolled.
        const endMovedUp = this.end() < this.lastEnd - 0.5;
        this.lastEnd = this.end();
        if (ownScroll) {
            return;
        }
        // Any move up lets go of the end, however small, or the slack below would snap it back.
        // Content shrinking also moves the position up, but leaves it right at the end.
        const distance = this.distanceFromEnd();
        const byPerson = this.touching || performance.now() - this.movedByPersonAt < glideGap;
        if (byPerson) {
            this.movedByPersonAt = performance.now();
        }
        if (distance < 0) {
            this.bounceEnd = this.end();
        }
        const bouncingBack = this.bounceEnd !== undefined && top >= this.bounceEnd - 1;
        const layoutMovedIt = this.stickToEnd && (endMovedUp || bouncingBack);
        const letsGo = !layoutMovedIt && (byPerson || !this.touchScreen);
        if (movedUp && distance >= 1 && !this.jumped && letsGo) {
            this.stickToEnd = false;
        } else if (distance <= endSlack && !this.touching) {
            this.stickToEnd = true;
        }
        this.pendingAnchor = undefined;
        this.renderSoon();
        this.settleLater();
    }

    // Whether a person's scroll is moving the list. iOS and macOS let one run past either end and
    // bounce back, and setting the position would stop that where it is, so it finishes on its own,
    // and the list goes back to following the end once it has.
    private isLeftAlone(): boolean {
        return this.inMotion() && !this.mustPlace && !this.jumped;
    }

    private inMotion(): boolean {
        return this.touching || performance.now() - this.movedByPersonAt < settleGap;
    }

    private isPastEitherEnd(): boolean {
        return this.scroller.scrollTop < 0 || this.distanceFromEnd() < 0;
    }

    private settleLater(): void {
        clearTimeout(this.settleTimer);
        this.settleTimer = window.setTimeout(() => {
            if (this.inMotion()) {
                // A finger holding still settles once it lifts.
                if (!this.touching) {
                    this.settleLater();
                }
                return;
            }
            this.bounceEnd = undefined;
            const then = this.onStill;
            this.onStill = undefined;
            then?.();
            // With nothing new to show, a glide that stopped just short of the end stays there.
            if (this.changedInMotion || this.drift !== 0 || this.isPastEitherEnd()) {
                this.renderSoon();
            }
        }, settleGap);
    }

    private end(): number {
        return this.scroller.scrollHeight - this.scroller.clientHeight;
    }

    private distanceFromEnd(): number {
        return this.end() - this.scroller.scrollTop;
    }

    private computeOffsets(): void {
        if (this.offsetsValid) {
            return;
        }
        const count = this.items.length;
        if (this.offsets.length < count + 1) {
            this.offsets = new Float64Array(Math.max(count + 1, this.offsets.length * 2));
        }
        let total = 0;
        for (let index = 0; index < count; index++) {
            this.offsets[index] = total;
            const item = this.items[index];
            total += item ? (this.heights.get(item.key) ?? this.estimate(item)) : 0;
        }
        this.offsets[count] = total;
        this.offsetsValid = true;
    }

    private estimate(item: Item): number {
        const drawn = this.drawnHeights.get(shape(item));
        return drawn ? drawn.total / drawn.count : estimatedHeight;
    }

    private learnHeight(item: Item, height: number): void {
        const drawn = this.drawnHeights.get(shape(item)) ?? { total: 0, count: 0 };
        this.drawnHeights.set(shape(item), { total: drawn.total + height, count: drawn.count + 1 });
    }

    private offsetOf(index: number): number {
        return this.offsets[index] ?? 0;
    }

    // The first item whose bottom is below `position`.
    private indexAt(position: number): number {
        let low = 0;
        let high = this.items.length;
        while (low < high) {
            const middle = (low + high) >> 1;
            if (this.offsetOf(middle + 1) <= position) {
                low = middle + 1;
            } else {
                high = middle;
            }
        }
        return Math.min(low, Math.max(0, this.items.length - 1));
    }

    private currentAnchor(): Anchor | undefined {
        if (this.pendingAnchor) {
            return this.pendingAnchor;
        }
        const top = this.scroller.scrollTop - this.drift;
        let index = this.indexAt(top);
        // What loads takes a loading row's place, so the message after it is what's being read.
        if (this.items[index]?.kind === "loading" && index + 1 < this.items.length) {
            index++;
        }
        const item = this.items[index];
        return item ? { key: item.key, offset: this.offsetOf(index) - top } : undefined;
    }

    private render(): void {
        // Measuring can show the estimates were off, which changes the range, so settle in a few passes.
        for (let pass = 0; pass < 4; pass++) {
            if (!this.renderPass()) {
                break;
            }
        }
        this.pendingAnchor = undefined;
        this.mustPlace = false;
        if (!this.inMotion()) {
            this.changedInMotion = false;
        }
        this.lastEnd = this.end();
        this.lastContentHeight = this.content.getBoundingClientRect().height;
        // While a bounce finishes, a reply can have put the end further down.
        const atEnd = this.stickToEnd || this.distanceFromEnd() <= endSlack;
        if (atEnd !== this.lastAtEnd) {
            this.lastAtEnd = atEnd;
            post({ type: "scrolled", atEnd });
        }
        const near = this.nearestLoadingRow();
        if (near !== this.loadingNear) {
            this.loadingNear = near;
            post({ type: "loadingNear", place: near ?? null });
        }
    }

    // Among what's drawn, which reaches past the screen, so a piece is asked for before its row shows.
    private nearestLoadingRow(): "top" | "gap" | undefined {
        const middle = this.scroller.scrollTop - this.drift + this.scroller.clientHeight / 2;
        let nearest: { place: "top" | "gap"; distance: number } | undefined;
        for (const item of this.rendered) {
            if (item.kind === "loading") {
                const distance = Math.abs(this.offsetOf(this.items.indexOf(item)) - middle);
                if (!nearest || distance < nearest.distance) {
                    nearest = { place: item.place, distance };
                }
            }
        }
        return nearest?.place;
    }

    // Returns whether a measured height changed, so another pass is needed.
    private renderPass(): boolean {
        const anchor = this.stickToEnd ? undefined : this.currentAnchor();
        this.computeOffsets();
        const count = this.items.length;
        const total = this.offsetOf(count);
        const viewport = this.scroller.clientHeight;

        let top: number;
        if (this.stickToEnd) {
            top = Math.max(0, total - viewport);
        } else if (anchor) {
            const index = this.items.findIndex((item) => item.key === anchor.key);
            top = index < 0 ? this.scroller.scrollTop - this.drift : this.offsetOf(index) - anchor.offset;
        } else {
            top = this.scroller.scrollTop - this.drift;
        }

        const start = count === 0 ? 0 : this.indexAt(Math.max(0, top - overscan));
        let end = start;
        while (end < count && this.offsetOf(end) < top + viewport + overscan) {
            end++;
        }
        this.drawRange(start, end);
        this.topSpacer.style.height = `${Math.max(0, this.offsetOf(start) + this.drift)}px`;
        this.bottomSpacer.style.height = `${total - this.offsetOf(end)}px`;

        let changed = false;
        for (const item of this.rendered) {
            const element = this.views.get(item.key)?.element;
            const height = element ? element.getBoundingClientRect().height : 0;
            if (this.heights.get(item.key) !== height) {
                if (!this.heights.has(item.key)) {
                    this.learnHeight(item, height);
                }
                this.heights.set(item.key, height);
                changed = true;
            }
        }
        if (changed) {
            this.offsetsValid = false;
            this.computeOffsets();
            this.bottomSpacer.style.height = `${this.offsetOf(count) - this.offsetOf(end)}px`;
        }

        const anchorIndex = anchor ? this.items.findIndex((item) => item.key === anchor.key) : -1;
        if (anchor && anchorIndex >= 0) {
            top = this.offsetOf(anchorIndex) - anchor.offset;
        }
        const leftAlone = this.isLeftAlone();
        if (!leftAlone) {
            this.drift = 0;
        } else if (!this.stickToEnd) {
            this.drift = Math.max(this.scroller.scrollTop - top, -this.offsetOf(start));
        }
        this.topSpacer.style.height = `${this.offsetOf(start) + this.drift}px`;
        if (!leftAlone) {
            const end = this.scroller.scrollHeight - viewport;
            const target = Math.max(0, Math.min(this.stickToEnd ? end : top, end));
            if (Math.abs(this.scroller.scrollTop - target) >= 1) {
                this.scroller.scrollTop = target;
                this.setScrollTop = this.scroller.scrollTop;
                this.lastScrollTop = this.setScrollTop;
            }
        }
        if (anchor) {
            this.pendingAnchor = anchor;
        }
        return changed;
    }

    private drawRange(start: number, end: number): void {
        const next = this.items.slice(start, end);
        const keep = new Set(next.map((item) => item.key));
        for (const item of this.rendered) {
            if (!keep.has(item.key)) {
                this.views.get(item.key)?.element.remove();
            }
        }
        let previous: Element | null = null;
        for (const item of next) {
            let view = this.views.get(item.key);
            if (!view) {
                view = createView(item);
                this.views.set(item.key, view);
            } else if (this.stale.has(item.key)) {
                view.update();
            }
            this.stale.delete(item.key);
            const expected: Element | null = previous ? previous.nextElementSibling : this.content.firstElementChild;
            if (expected !== view.element) {
                if (previous) {
                    previous.after(view.element);
                } else {
                    this.content.prepend(view.element);
                }
            }
            previous = view.element;
        }
        this.rendered = next;
        this.trimViews(keep);
    }

    // Keeps views of items scrolled past for a while, so scrolling back doesn't rebuild them.
    private trimViews(visible: Set<number>): void {
        if (this.views.size <= maxCachedViews) {
            return;
        }
        for (const key of this.views.keys()) {
            if (this.views.size <= maxCachedViews) {
                break;
            }
            if (!visible.has(key)) {
                this.views.delete(key);
                this.stale.delete(key);
            }
        }
    }
}
