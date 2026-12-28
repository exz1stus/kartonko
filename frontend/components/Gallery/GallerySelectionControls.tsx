"use client";

import { useEffect } from "react";
import { ListChecks } from "lucide-react";
import { setActiveGalleryScope, useActiveGalleryScope, useGallerySelection } from "@/hooks/useGallerySelection";
import { hasDialog } from "@/lib/keys";
import { useTranslations } from "@/contexts/LocaleContext";

const isTyping = ({ target }: KeyboardEvent) =>
    target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement || (target instanceof HTMLElement && target.isContentEditable);

/** Selection keys of a gallery, and a button for touch screens, which have no keys. */
export default function GallerySelectionControls({ scope, images }: { scope: string; images: { id: number; user_id: number }[] }) {
    const { t } = useTranslations();
    const selectionMode = useGallerySelection(scope, (state) => state.selectionMode);
    const selectedCount = useGallerySelection(scope, (state) => state.selectedIds.length);
    const setSelectionMode = useGallerySelection(scope, (state) => state.setSelectionMode);
    const selectMany = useGallerySelection(scope, (state) => state.selectMany);
    const clear = useGallerySelection(scope, (state) => state.clear);
    const activeScope = useActiveGalleryScope((state) => state.scope);
    const resetSelection = useGallerySelection(scope, (state) => state.reset);
    const registerImages = useGallerySelection(scope, (state) => state.registerImages);

    useEffect(() => registerImages(images), [images, registerImages]);

    // Keys work before anything was clicked.
    useEffect(() => {
        const previous = useActiveGalleryScope.getState().scope;
        setActiveGalleryScope(scope);
        return () => {
            if (useActiveGalleryScope.getState().scope === scope) setActiveGalleryScope(previous);
        };
    }, [scope]);

    useEffect(() => {
        const onKeyDown = (event: KeyboardEvent) => {
            if (activeScope !== scope || event.defaultPrevented || isTyping(event) || hasDialog()) return;
            const command = event.ctrlKey || event.metaKey;
            if (event.key === "Escape") { setSelectionMode(false); clear(); }
            else if (command && event.key.toLowerCase() === "a") { event.preventDefault(); selectMany(images.map((image) => image.id)); }
            else if (command && event.key.toLowerCase() === "d" && selectedCount) { event.preventDefault(); clear(); }
        };
        window.addEventListener("keydown", onKeyDown);
        return () => window.removeEventListener("keydown", onKeyDown);
    }, [activeScope, clear, images, scope, selectMany, selectedCount, setSelectionMode]);

    // Only for looks: globals.css keeps the cards still while Shift is held.
    useEffect(() => {
        const root = document.documentElement;
        const onKeyDown = (event: KeyboardEvent) => { if (event.key === "Shift" && !isTyping(event)) root.dataset.gallerySelecting = ""; };
        const stop = () => { delete root.dataset.gallerySelecting; };
        const onKeyUp = (event: KeyboardEvent) => { if (event.key === "Shift") stop(); };
        window.addEventListener("keydown", onKeyDown);
        window.addEventListener("keyup", onKeyUp);
        window.addEventListener("blur", stop);
        return () => {
            stop();
            window.removeEventListener("keydown", onKeyDown);
            window.removeEventListener("keyup", onKeyUp);
            window.removeEventListener("blur", stop);
        };
    }, []);
    useEffect(() => () => resetSelection(), [resetSelection]);

    return <button type="button" aria-pressed={selectionMode} onClick={() => { setActiveGalleryScope(scope); setSelectionMode(!selectionMode); }} className={`mr-3 sm:mr-4 hidden min-h-11 pointer-coarse:inline-flex shrink-0 items-center gap-2 rounded-xl border px-3 py-2 text-sm transition ${selectionMode ? "gallery-selection-toggle-selected" : "border-surface-30 hover:bg-surface-20"}`}>
        <ListChecks size={18} />
        {/* Only the icon on phones, where the search needs the space. */}
        <span className={selectionMode ? undefined : "sr-only sm:not-sr-only"}>{selectionMode ? `${t("gallery.done")}${selectedCount ? ` · ${selectedCount}` : ""}` : t("gallery.selectImages")}</span>
    </button>;
}
