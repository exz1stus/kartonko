"use client";

import { MouseEvent, useCallback, useEffect, useState } from "react";
import { Check, EyeOff, Plus, X } from "lucide-react";
import { bar, chip, iconButton, primaryButton } from "@/components/controls";
import GalleryToolbar from "@/components/Gallery/GalleryToolbar";
import InfiniteImageGrid from "@/components/Gallery/InfiniteImageGrid";
import Scrollbar from "@/components/template/Scrollbar";
import { useTranslations } from "@/contexts/LocaleContext";
import { getGallerySelectionState, useGallerySelection } from "@/hooks/useGallerySelection";
import useInfiniteScroll from "@/hooks/useInfiniteScroll";
import useRemovals from "@/hooks/useRemovals";
import { getImagesByQuery } from "@/lib/api/generated/client";
import { ImageMetadata } from "@/lib/api/generated/model";
import { imagesDeletedEvent } from "@/lib/image/deletedImages";
import { emptyForUnknownUser, SearchQuery } from "@/lib/query";

interface Props {
    boardId: number;
    boardName: string;
    boardImageIds: Set<number>;
    initialImages: ImageMetadata[];
    onAdd: (imageIds: number[]) => Promise<void>;
    onImagesDropped: (imageIds: number[], sourceBoardId?: number, sourceScope?: string) => void;
    onClose: () => void;
}

/** Everything that could be added to a board. Works like Discover, but adds to the board. */
export default function BoardImagePicker({ boardId, boardName, boardImageIds, initialImages, onAdd, onImagesDropped, onClose }: Props) {
    const { t } = useTranslations();
    const scope = `board:${boardId}:picker`;
    const [query, setQuery] = useState<SearchQuery>({});
    const [hideAdded, setHideAdded] = useState(false);
    const fetchPage = useCallback((query: SearchQuery, cursor: number, limit: number) =>
        emptyForUnknownUser(query, getImagesByQuery({ ...query, cursor, limit })), []);
    const { removeItems, ...results } = useInfiniteScroll({
        query,
        fetchFn: fetchPage,
        requestSize: 30,
        initRequestSize: 30,
        initialItems: initialImages,
        initialReachedEnd: initialImages.length < 30,
    });
    useEffect(() => {
        const onImagesDeleted = (event: Event) => {
            const deleted = new Set((event as CustomEvent<number[]>).detail);
            removeItems((image) => deleted.has(image.id));
        };
        window.addEventListener(imagesDeletedEvent, onImagesDeleted);
        return () => window.removeEventListener(imagesDeletedEvent, onImagesDeleted);
    }, [removeItems]);
    useRemovals(scope, { tags: query.tags, onUntagged: (ids) => removeItems((image) => ids.includes(image.id)) });
    const setTargetBoard = useGallerySelection(scope, (state) => state.setTargetBoard);
    useEffect(() => {
        setTargetBoard({ id: boardId, name: boardName });
        return () => setTargetBoard(null);
    }, [boardId, boardName, setTargetBoard]);
    const images = hideAdded ? results.items.filter((image) => !boardImageIds.has(image.id)) : results.items;

    /** Adds the image under the pointer, or the whole selection if it is part of it. */
    const onContextMenu = (event: MouseEvent) => {
        const card = (event.target as HTMLElement).closest<HTMLElement>("[data-gallery-image-id]");
        if (!card) return;
        event.preventDefault();
        const id = Number(card.dataset.galleryImageId);
        const { selectedIds } = getGallerySelectionState(scope);
        void onAdd(selectedIds.includes(id) ? selectedIds : [id]);
    };

    return (
        <section aria-label={t("boardPicker.findImages")} className="flex flex-col h-full min-h-0">
            <div className={bar}>
                <h2 className="flex-1 min-w-0 font-medium truncate">{t("boardPicker.findImages")}</h2>
                <button type="button" aria-pressed={hideAdded} onClick={() => setHideAdded((value) => !value)} className={chip(hideAdded)}><EyeOff size={16} />{t("boardPicker.hideAdded")}</button>
                <button type="button" onClick={onClose} aria-label={t("discover.close")} title={t("discover.close")} className={iconButton}><X size={18} /></button>
            </div>
            <GalleryToolbar scope={scope} images={images} onQueryChange={setQuery} />
            <p className="px-4 py-2 border-surface-20 border-b text-muted-foreground text-sm pointer-coarse:hidden">{t("boardPicker.hint")}</p>
            <Scrollbar className="flex-1 min-h-0 overflow-x-hidden lg:overscroll-contain">
                <div onContextMenu={onContextMenu} className="min-h-full">
                    <InfiniteImageGrid
                        selectionScope={scope}
                        images={images}
                        loading={results.loading}
                        reachedEnd={results.reachedEnd}
                        error={results.error}
                        retry={results.retry}
                        sentinelRef={results.sentinelRef}
                        emptyMessage={t("gallery.noResults")}
                        dropIntent={{ tags: query.tags, actions: [{ kind: "add_to_board", boardId, boardName }] }}
                        onImagesDropped={(imageIds, sourceBoardId, sourceScope) => {
                            if (sourceScope !== scope) onImagesDropped(imageIds, sourceBoardId, sourceScope);
                        }}
                        previewAction={(image, close) => !boardImageIds.has(image.id) && (
                            <button type="button" onClick={() => { close(); void onAdd([image.id]); }} className={primaryButton}><Plus size={16} />{t("boards.addToBoard")}</button>
                        )}
                        renderAction={(image) => {
                            if (!boardImageIds.has(image.id)) return null;
                            const label = t("boards.onBoard", { name: image.filename || t("image.unnamed") });
                            return <span data-uploaded role="img" aria-label={label} title={label} className="flex justify-center items-center bg-green-600 shadow-md rounded-full size-8 text-white"><Check size={16} /></span>;
                        }}
                    />
                </div>
            </Scrollbar>
        </section>
    );
}
