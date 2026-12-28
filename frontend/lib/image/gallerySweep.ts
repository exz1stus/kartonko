import { create } from "zustand";

export interface Bounds { left: number; top: number; width: number; height: number }

/** The rectangle on screen. Not in the selection store, so that cards ignore its moves. */
export const useMarquee = create<{ bounds: Bounds | null }>(() => ({ bounds: null }));

/** Pointer movement that still counts as a click. */
const CLICK_PX = 4;
/** Distance from the edge of the scroll area where it starts to scroll. */
const EDGE_PX = 48;
const SCROLL_PX_PER_SECOND = 14;
const MAX_SCROLL_PX_PER_SECOND = 2400;

const cardsOf = (grid: HTMLElement) => Array.from(grid.querySelectorAll<HTMLElement>("[data-gallery-image-id]"));

const boundsOf = (ax: number, ay: number, bx: number, by: number): Bounds =>
    ({ left: Math.min(ax, bx), top: Math.min(ay, by), width: Math.abs(ax - bx), height: Math.abs(ay - by) });

const touches = (a: Bounds, b: Bounds) =>
    a.left <= b.left + b.width && b.left <= a.left + a.width && a.top <= b.top + b.height && b.top <= a.top + a.height;

/** Cards in the rectangle between two cards. Only the last one if the first is gone. */
export function idsBetween(grid: HTMLElement, from: number | null, to: number): number[] {
    const cards = cardsOf(grid).map((card) => ({ id: Number(card.dataset.galleryImageId), rect: card.getBoundingClientRect() }));
    const a = cards.find(({ id }) => id === from)?.rect;
    const b = cards.find(({ id }) => id === to)?.rect;
    if (!a || !b) return [to];
    const left = Math.min(a.left, b.left);
    const top = Math.min(a.top, b.top);
    const area = { left, top, width: Math.max(a.right, b.right) - left, height: Math.max(a.bottom, b.bottom) - top };
    return cards.filter(({ rect }) => touches(rect, area)).map(({ id }) => id);
}

function scrollParent(element: HTMLElement): HTMLElement | null {
    for (let parent = element.parentElement; parent; parent = parent.parentElement) {
        const { overflowY } = getComputedStyle(parent);
        if ((overflowY === "auto" || overflowY === "scroll") && parent.scrollHeight > parent.clientHeight) return parent;
    }
    return null;
}

interface Handlers {
    /** Released without moving. */
    onClick: () => void;
    onStart: () => void;
    onChange: (ids: number[]) => void;
    onEnd: (cancelled: boolean) => void;
}

/**
 * Follows the mouse from a press until its release and selects with a rectangle.
 * Positions are relative to the grid, so scrolling does not change them and cards
 * are measured again only when the layout changes. Returns a function to cancel.
 */
export function startSweep(grid: HTMLElement, startX: number, startY: number, { onClick, onStart, onChange, onEnd }: Handlers): () => void {
    const origin = grid.getBoundingClientRect();
    const fromX = startX - origin.left;
    const fromY = startY - origin.top;
    let x = startX;
    let y = startY;
    let moved = false;
    let frame = 0;
    let lastTime = 0;
    let scroller: HTMLElement | null = null;
    let cards: { id: number; rect: Bounds }[] | null = null;
    let ids: number[] = [];
    const observer = new ResizeObserver(() => { cards = null; });

    const measure = (gridRect: DOMRect) => cardsOf(grid).map((card) => {
        const rect = card.getBoundingClientRect();
        return {
            id: Number(card.dataset.galleryImageId),
            rect: { left: rect.left - gridRect.left, top: rect.top - gridRect.top, width: rect.width, height: rect.height },
        };
    });

    const update = () => {
        const gridRect = grid.getBoundingClientRect();
        cards ??= measure(gridRect);
        const area = boundsOf(fromX, fromY, x - gridRect.left, y - gridRect.top);
        const next = cards.filter(({ rect }) => touches(rect, area)).map(({ id }) => id);
        if (next.length !== ids.length || next.some((id, index) => id !== ids[index])) {
            ids = next;
            onChange(ids);
        }

        const view = scroller?.getBoundingClientRect() ?? new DOMRect(0, 0, window.innerWidth, window.innerHeight);
        const left = Math.max(area.left + gridRect.left, view.left);
        const top = Math.max(area.top + gridRect.top, view.top);
        const bounds = {
            left,
            top,
            width: Math.max(0, Math.min(area.left + area.width + gridRect.left, view.right) - left),
            height: Math.max(0, Math.min(area.top + area.height + gridRect.top, view.bottom) - top),
        };
        const shown = useMarquee.getState().bounds;
        if (!shown || shown.left !== bounds.left || shown.top !== bounds.top || shown.width !== bounds.width || shown.height !== bounds.height)
            useMarquee.setState({ bounds });
    };

    const scrollAtEdge = (seconds: number) => {
        if (!scroller) return;
        const view = scroller.getBoundingClientRect();
        // Faster the further the pointer is, also when it is outside.
        const distance = Math.min(0, y - view.top - EDGE_PX) + Math.max(0, y - view.bottom + EDGE_PX);
        if (!distance) return;
        const speed = Math.min(MAX_SCROLL_PX_PER_SECOND, Math.abs(distance) * SCROLL_PX_PER_SECOND);
        const step = Math.max(1, Math.round(speed * seconds));
        scroller.scrollTop += Math.sign(distance) * step;
    };

    const onFrame = (time: number) => {
        scrollAtEdge(Math.min(0.05, (time - lastTime) / 1000));
        lastTime = time;
        update();
        frame = requestAnimationFrame(onFrame);
    };

    const onMove = (event: PointerEvent) => {
        // The release was missed, for example because of a dialog.
        if (event.buttons === 0) return stop(false);
        x = event.clientX;
        y = event.clientY;
        if (moved || Math.hypot(x - startX, y - startY) < CLICK_PX) return;
        moved = true;
        scroller = scrollParent(grid);
        observer.observe(grid);
        document.documentElement.dataset.gallerySweeping = "";
        onStart();
        lastTime = performance.now();
        frame = requestAnimationFrame(onFrame);
    };
    const onUp = (event: PointerEvent) => {
        x = event.clientX;
        y = event.clientY;
        // The browser sends a click next, which must not open the image.
        const ignoreClick = (click: MouseEvent) => { click.preventDefault(); click.stopPropagation(); };
        window.addEventListener("click", ignoreClick, { capture: true, once: true });
        setTimeout(() => window.removeEventListener("click", ignoreClick, { capture: true }));
        if (moved) update();
        stop(false);
        if (!moved) onClick();
    };
    const onKeyDown = (event: KeyboardEvent) => {
        if (event.key !== "Escape") return;
        event.preventDefault();
        event.stopImmediatePropagation();
        stop(true);
    };
    const onCancel = () => stop(true);
    const onBlur = () => stop(false);

    const stop = (cancelled: boolean) => {
        window.removeEventListener("pointermove", onMove);
        window.removeEventListener("pointerup", onUp);
        window.removeEventListener("pointercancel", onCancel);
        window.removeEventListener("blur", onBlur);
        window.removeEventListener("keydown", onKeyDown, { capture: true });
        cancelAnimationFrame(frame);
        observer.disconnect();
        if (!moved) return;
        delete document.documentElement.dataset.gallerySweeping;
        useMarquee.setState({ bounds: null });
        onEnd(cancelled);
    };

    window.addEventListener("pointermove", onMove);
    window.addEventListener("pointerup", onUp);
    window.addEventListener("pointercancel", onCancel);
    window.addEventListener("blur", onBlur);
    window.addEventListener("keydown", onKeyDown, { capture: true });
    return () => stop(true);
}
