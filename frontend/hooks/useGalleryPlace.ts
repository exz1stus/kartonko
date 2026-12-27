"use client";

import { useCallback, useLayoutEffect, useRef } from "react";

/** An image on screen and its distance from the top of the scrolled area. */
export interface Anchor {
    id: string;
    top: number;
}

/** Closer to the top than this, new images may push the others down. */
export const GALLERY_TOP_PX = 50;

const cardId = (card: HTMLElement) => card.dataset.galleryImageId!;

function scrollParent(element: HTMLElement): HTMLElement | null {
    for (let parent = element.parentElement; parent; parent = parent.parentElement)
        if (/auto|scroll/.test(getComputedStyle(parent).overflowY)) return parent;
    return null;
}

/**
 * Keeps the images on screen where they are when the grid changes around them,
 * and starts at the given ones. `anchors` is empty at the top, and `onTop` tells
 * when the user is back there.
 */
export default function useGalleryPlace(initial: Anchor[] = [], onTop?: () => void) {
    const anchors = useRef(initial);
    const scrollerRef = useRef<HTMLElement | null>(null);
    const onTopRef = useRef(onTop);
    useLayoutEffect(() => { onTopRef.current = onTop; });

    const gridRef = useCallback((grid: HTMLElement | null) => {
        const scroller = grid && scrollParent(grid);
        if (!scroller) return;
        scrollerRef.current = scroller;
        let scrolled = scroller.scrollTop;

        const read = () => {
            scrolled = scroller.scrollTop;
            if (scrolled <= GALLERY_TOP_PX) {
                const wasBelow = anchors.current.length > 0;
                anchors.current = [];
                if (wasBelow) onTopRef.current?.();
                return;
            }
            const view = scroller.getBoundingClientRect();
            // Several, because the first one may be deleted later.
            anchors.current = [...grid.querySelectorAll<HTMLElement>("[data-gallery-image-id]")].flatMap((card) => {
                const { top, bottom } = card.getBoundingClientRect();
                return bottom > view.top && top < view.bottom ? { id: cardId(card), top: top - view.top } : [];
            }).sort((a, b) => Math.abs(a.top) - Math.abs(b.top));
        };

        const keep = () => {
            if (!anchors.current.length) return;
            const cards = new Map([...grid.querySelectorAll<HTMLElement>("[data-gallery-image-id]")].map((card) => [cardId(card), card]));
            const anchor = anchors.current.find(({ id }) => cards.has(id));
            if (!anchor) return;
            // The user may have scrolled since the last scroll event, but at the
            // end the browser did it because the grid is shorter now.
            const cut = scroller.scrollTop < scrolled && scroller.scrollTop + scroller.clientHeight >= scroller.scrollHeight - 1;
            const expected = anchor.top - (cut ? 0 : scroller.scrollTop - scrolled);
            const top = cards.get(anchor.id)!.getBoundingClientRect().top - scroller.getBoundingClientRect().top;
            if (Math.abs(top - expected) < 1) return;
            scroller.scrollTop += top - expected;
            read();
            // A resize changes the grid more than once. Follow the same image.
            anchors.current.sort((a, b) => Number(b.id === anchor.id) - Number(a.id === anchor.id));
        };

        // The browser's own version loses the image when it changes columns.
        scroller.style.overflowAnchor = "none";
        const onScroll = () => {
            if (scroller.scrollTop !== scrolled) read();
        };
        scroller.addEventListener("scroll", onScroll, { passive: true });
        const mutations = new MutationObserver(keep);
        mutations.observe(grid, { childList: true, subtree: true });
        const resizes = new ResizeObserver(keep);
        resizes.observe(grid);
        return () => {
            scroller.style.overflowAnchor = "";
            scroller.removeEventListener("scroll", onScroll);
            mutations.disconnect();
            resizes.disconnect();
        };
    }, []);

    const scrollToTop = useCallback(() => scrollerRef.current?.scrollTo({ top: 0, behavior: "smooth" }), []);

    return { anchors, gridRef, scrollToTop };
}
