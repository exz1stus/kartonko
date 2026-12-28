"use client";

import { MouseEvent, PointerEvent, ReactNode, Ref, useEffect, useRef } from "react";
import { getGallerySelectionState, setActiveGalleryScope, useGallerySelection } from "@/hooks/useGallerySelection";
import { idsBetween, startSweep } from "@/lib/image/gallerySweep";
import { sweepSelection } from "@/lib/image/rangeSelection";

interface Props {
    scope: string;
    gridRef?: Ref<HTMLDivElement>;
    className: string;
    children: ReactNode;
}

const cardId = (target: EventTarget) => {
    const card = (target as HTMLElement).closest<HTMLElement>("[data-gallery-image-id]");
    return card ? Number(card.dataset.galleryImageId) : null;
};
const isControl = (target: EventTarget) => !!(target as HTMLElement).closest("button, a, input");
/** Without a key, a press on a card opens or drags it. */
const selects = (event: MouseEvent) =>
    event.button === 0 && !isControl(event.target) && (event.shiftKey || event.ctrlKey || event.metaKey || cardId(event.target) === null);

/**
 * Selects images with the mouse like a file manager:
 * Shift+click a range, Ctrl+click one image, and a rectangle by dragging with
 * either key or from an empty place. It is separate from the grid, so that the
 * images are not drawn again when the mode changes.
 */
export default function SelectionArea({ scope, gridRef, className, children }: Props) {
    const selectionMode = useGallerySelection(scope, (state) => state.selectionMode);
    const cancelSweep = useRef<() => void>(undefined);
    useEffect(() => () => cancelSweep.current?.(), [scope]);

    const onPointerDown = (event: PointerEvent<HTMLDivElement>) => {
        if (event.pointerType !== "mouse" || !selects(event)) return;
        const grid = event.currentTarget;
        const pressed = cardId(event.target);
        const range = event.shiftKey;
        const command = event.ctrlKey || event.metaKey;
        const { selectedIds: base, anchorId, select, toggle, clear, setSweepBase } = getGallerySelectionState(scope);
        const mode = range ? "add" : command ? "invert" : "replace";
        setActiveGalleryScope(scope);

        let swept: number[] = [];
        cancelSweep.current = startSweep(grid, event.clientX, event.clientY, {
            onClick: () => {
                if (pressed === null) {
                    if (!range && !command) clear();
                } else if (range) {
                    const ids = idsBetween(grid, anchorId, pressed);
                    // A new range starts here if the old start is gone.
                    const start = anchorId !== null && ids.includes(anchorId) ? anchorId : pressed;
                    select(command ? sweepSelection(base, ids, "add") : ids, start);
                } else toggle(pressed);
            },
            onStart: () => {
                setSweepBase(mode === "replace" ? [] : base);
                if (mode === "replace") select([], null);
            },
            onChange: (ids) => {
                swept = ids;
                select(sweepSelection(base, ids, mode), anchorId);
            },
            onEnd: (cancelled) => {
                if (cancelled) select(base, anchorId);
                else select(getGallerySelectionState(scope).selectedIds, pressed ?? swept[0] ?? anchorId);
                setSweepBase(null);
            },
        });
    };

    const onMouseDown = (event: MouseEvent) => {
        if (!selects(event)) return;
        // No text selection and no dragging of the image. The browser then leaves
        // the focus alone too, but keys should no longer go to the search.
        event.preventDefault();
        if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
    };

    return <div
        ref={gridRef}
        data-gallery-grid
        data-gallery-selection-scope={scope}
        data-select-mode={selectionMode || undefined}
        onPointerDown={onPointerDown}
        onMouseDown={onMouseDown}
        className={className}
    >
        {children}
    </div>;
}
