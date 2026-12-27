"use client";

import { useEffect, useState } from "react";
import { usePathname } from "next/navigation";
import { useAuth } from "@/contexts/AuthContext";
import { getGallerySelectionState } from "@/hooks/useGallerySelection";
import useHeldKeys from "@/hooks/useHeldKeys";
import { DISCOVER_SCOPE } from "@/lib/discover/selection";
import { GALLERY_IMAGES_MIME } from "@/lib/image/galleryDrag";
import { KeyContext } from "@/lib/keyHints";
import { hasDialog, isTyping } from "@/lib/keys";
import { UserDataResponse } from "@/lib/api/generated/model";

const nothing: KeyContext = {
    area: null, over: null, typing: null, dragging: null, dialog: false, hasSearch: false, selected: 0, canDelete: false, shift: false, command: false,
};

/** Reads the page itself, so that components do not have to report what they show. */
function readContext(pointed: Element | null, dragging: KeyContext["dragging"], user: UserDataResponse | null): KeyContext {
    const focused = document.activeElement;
    // The grid under the pointer, or the only one on the page.
    const grid = pointed?.closest<HTMLElement>("[data-gallery-grid]") ?? document.querySelector<HTMLElement>("[data-gallery-grid]");
    const queue = document.querySelector<HTMLElement>("[data-upload-queue]");
    const scope = grid?.dataset.gallerySelectionScope;
    const context: KeyContext = {
        ...nothing,
        ...useHeldKeys.getState(),
        dragging,
        dialog: hasDialog(),
        hasSearch: document.querySelector("[role=search]") !== null,
        typing: !isTyping(focused) ? null : focused?.closest("[role=search]") ? "search" : focused?.matches("[data-tag-input]") ? "tags" : "text",
        over: dragging ? (pointed?.closest("[data-drop-zone]") ? "drop" : null)
            : pointed?.closest("[data-removable-tag]") ? "tag"
            : pointed?.closest("[data-gallery-image-id], [data-queue-item]") ? "image" : null,
    };
    if (queue) {
        const selected = Number(queue.dataset.uploadQueue);
        return { ...context, area: "queue", selected, canDelete: selected > 0 };
    }
    if (!scope) return context;
    const { selectedIds, imageOwners } = getGallerySelectionState(scope);
    const area = scope === DISCOVER_SCOPE ? "discover" : scope.endsWith(":picker") ? "picker" : "gallery";
    return {
        ...context,
        area,
        selected: selectedIds.length,
        canDelete: area === "gallery" && !!user && selectedIds.length > 0 && (user.privilege === "Moderator" || selectedIds.every((id) => imageOwners[id] === user.id)),
    };
}

const same = (a: KeyContext, b: KeyContext) => (Object.keys(a) as (keyof KeyContext)[]).every((key) => a[key] === b[key]);

/** What the keys and the mouse would act on, read again after everything the user does. */
export default function useKeyContext(): KeyContext {
    const { user } = useAuth();
    const pathname = usePathname();
    const [context, setContext] = useState(nothing);

    useEffect(() => {
        let pointed: Element | null = null;
        let dragging: KeyContext["dragging"] = null;
        let frame = 0;
        // Once per frame, and after the page has handled the event.
        const update = () => {
            frame ||= requestAnimationFrame(() => {
                frame = 0;
                const next = readContext(pointed?.isConnected ? pointed : null, dragging, user);
                setContext((current) => same(current, next) ? current : next);
            });
        };
        const onPointer = (event: Event) => {
            pointed = event.target instanceof Element ? event.target : null;
            dragging = null; // There are no pointer events during a drag.
            update();
        };
        const onDrag = (event: DragEvent) => {
            pointed = event.target instanceof Element ? event.target : null;
            const types = event.dataTransfer?.types;
            dragging = types?.includes(GALLERY_IMAGES_MIME) ? "images" : types?.includes("Files") ? "files" : null;
            update();
        };
        const onDragEnd = () => { dragging = null; update(); };
        const onDragLeave = (event: DragEvent) => { if (!event.relatedTarget) onDragEnd(); };

        const listeners = new AbortController();
        const options = { capture: true, passive: true, signal: listeners.signal };
        window.addEventListener("pointermove", onPointer, options);
        window.addEventListener("dragover", onDrag, options);
        window.addEventListener("dragleave", onDragLeave, options);
        for (const type of ["drop", "dragend"]) window.addEventListener(type, onDragEnd, options);
        for (const type of ["keydown", "keyup", "click", "pointerup", "focusin", "focusout", "blur", "scroll"]) window.addEventListener(type, update, options);
        update();
        return () => {
            listeners.abort();
            cancelAnimationFrame(frame);
        };
    }, [pathname, user]);

    return context;
}
