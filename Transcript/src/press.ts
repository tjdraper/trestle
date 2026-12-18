// A touch held still on an element calls `show`. Returns whether the touch that just ended did, so it
// doesn't also count as a tap.
export function longPress(element: HTMLElement, delay: number, show: (x: number, y: number) => void): () => boolean {
    let timer: ReturnType<typeof setTimeout> | undefined;
    let start = { x: 0, y: 0 };
    let shown = false;
    const cancel = () => {
        clearTimeout(timer);
        timer = undefined;
    };
    element.addEventListener(
        "touchstart",
        (event) => {
            const touch = event.touches[0];
            if (!touch || event.touches.length > 1) {
                cancel();
                return;
            }
            shown = false;
            start = { x: touch.clientX, y: touch.clientY };
            timer = setTimeout(() => {
                timer = undefined;
                shown = true;
                show(start.x, start.y);
            }, delay);
        },
        { passive: true },
    );
    element.addEventListener(
        "touchmove",
        (event) => {
            const touch = event.touches[0];
            if (touch && Math.hypot(touch.clientX - start.x, touch.clientY - start.y) > 10) {
                cancel();
            }
        },
        { passive: true },
    );
    element.addEventListener("touchend", cancel);
    element.addEventListener("touchcancel", cancel);
    return () => {
        const wasShown = shown;
        shown = false;
        return wasShown;
    };
}
