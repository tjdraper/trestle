import { post } from "./bridge.ts";
import { createView, type ItemView } from "./elements.ts";
import type { Item } from "./session.ts";

// Draws only the items near the visible part of the transcript, with spacers standing in for the
// rest, so a session of thousands of messages opens and scrolls as fast as a short one (§10 of the
// plan). Heights of items never drawn are estimates, corrected as each one is measured.

const estimatedHeight = 96;
const overscan = 1200;
const maxCachedViews = 300;
// How close to the end counts as being at it, so a streaming reply keeps the end in view.
const endSlack = 24;

interface Anchor {
    key: number;
    offset: number;
}

export class VirtualList {
    private readonly scroller: HTMLElement;
    private readonly content = document.createElement("div");
    private readonly topSpacer = document.createElement("div");
    private readonly bottomSpacer = document.createElement("div");
    private items: Item[] = [];
    private heights = new Map<number, number>();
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
                if (event.deltaY < 0 && this.stickToEnd && this.scroller.scrollTop > 0) {
                    this.stickToEnd = false;
                    this.pendingAnchor = undefined;
                }
            },
            { passive: true },
        );
        new ResizeObserver(() => this.resized()).observe(scroller);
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
        this.pendingAnchor = undefined;
        this.schedule();
    }

    scrollToItem(index: number): void {
        const item = this.items[index];
        if (!item) {
            return;
        }
        this.stickToEnd = false;
        this.pendingAnchor = { key: item.key, offset: 0 };
        this.schedule();
    }

    scrollToEnd(): void {
        this.stopMomentum();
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
        this.scroller.scrollBy({ top: pages * this.scroller.clientHeight * 0.9 });
    }

    scrollToTop(): void {
        this.stopMomentum();
        this.stickToEnd = false;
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
        if (height < this.lastClientHeight && this.lastAtEnd) {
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
        if (ownScroll) {
            return;
        }
        // Any move up lets go of the end, however small, or the slack below would snap it back.
        // Content shrinking also moves the position up, but leaves it right at the end.
        const distance = this.distanceFromEnd();
        if (movedUp && distance >= 1) {
            this.stickToEnd = false;
        } else if (distance <= endSlack) {
            this.stickToEnd = true;
        }
        this.pendingAnchor = undefined;
        this.schedule();
    }

    private distanceFromEnd(): number {
        return this.scroller.scrollHeight - this.scroller.scrollTop - this.scroller.clientHeight;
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
            total += (item && this.heights.get(item.key)) ?? estimatedHeight;
        }
        this.offsets[count] = total;
        this.offsetsValid = true;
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
        const top = this.scroller.scrollTop;
        const index = this.indexAt(top);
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
        const atEnd = this.distanceFromEnd() <= endSlack;
        if (atEnd !== this.lastAtEnd) {
            this.lastAtEnd = atEnd;
            post({ type: "scrolled", atEnd });
        }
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
            top = index < 0 ? this.scroller.scrollTop : this.offsetOf(index) - anchor.offset;
        } else {
            top = this.scroller.scrollTop;
        }

        const start = count === 0 ? 0 : this.indexAt(Math.max(0, top - overscan));
        let end = start;
        while (end < count && this.offsetOf(end) < top + viewport + overscan) {
            end++;
        }
        this.drawRange(start, end);
        this.topSpacer.style.height = `${this.offsetOf(start)}px`;
        this.bottomSpacer.style.height = `${total - this.offsetOf(end)}px`;

        let changed = false;
        for (const item of this.rendered) {
            const element = this.views.get(item.key)?.element;
            const height = element ? element.getBoundingClientRect().height : 0;
            if (this.heights.get(item.key) !== height) {
                this.heights.set(item.key, height);
                changed = true;
            }
        }
        if (changed) {
            this.offsetsValid = false;
            this.computeOffsets();
            this.bottomSpacer.style.height = `${this.offsetOf(count) - this.offsetOf(end)}px`;
        }

        let target: number;
        if (this.stickToEnd) {
            target = this.scroller.scrollHeight - viewport;
        } else if (anchor) {
            const index = this.items.findIndex((item) => item.key === anchor.key);
            target = index < 0 ? top : this.offsetOf(index) - anchor.offset;
        } else {
            target = top;
        }
        target = Math.max(0, Math.min(target, this.scroller.scrollHeight - viewport));
        if (Math.abs(this.scroller.scrollTop - target) >= 1) {
            this.scroller.scrollTop = target;
            this.setScrollTop = this.scroller.scrollTop;
            this.lastScrollTop = this.setScrollTop;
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
