"use client";
import Image from "next/image";
import PerspectiveCard from "./PerspectiveCard";
import React, { isValidElement, memo, useRef } from "react";
import { ImageMetadata } from "@/lib/api/generated/model";
import { getGallerySelectionState, isSelected, setActiveGalleryScope, useGallerySelection } from "@/hooks/useGallerySelection";
import { GALLERY_IMAGES_MIME, GALLERY_SOURCE_BOARD_MIME, GALLERY_SOURCE_SCOPE_MIME } from "@/lib/image/galleryDrag";
import { skipsOptimizer } from "@/lib/visibility";
import { Check } from "lucide-react";
import { useTranslations } from "@/contexts/LocaleContext";
import { idsBetween } from "@/lib/image/gallerySweep";
interface Props {
    image: ImageMetadata;
    className?: string;
    style?: React.CSSProperties;
    action?: React.ReactNode;
    onClick: (image: ImageMetadata) => void;
    dragSourceBoardId?: number;
    selectionScope: string;
    /** File of an image that is not uploaded. It cannot be dragged to boards. */
    externalSrc?: string;
}

const ImageCard: React.FC<Props> = ({ image, className, style, action, onClick, dragSourceBoardId, selectionScope, externalSrc }) => {
    const { filename, hash, width, height } = image;
    const { t } = useTranslations();
    const label = filename || t("image.unnamed");
    const selfRef = useRef<HTMLDivElement>(null);
    const dragPreviewRef = useRef<HTMLElement | null>(null);
    const selected = useGallerySelection(selectionScope, (state) => isSelected(state, image.id));
    const setDragging = useGallerySelection(selectionScope, (state) => state.setDragging);
    const activateImage = () => onClick(image);

    const toggleSelection = () => {
        setActiveGalleryScope(selectionScope);
        getGallerySelectionState(selectionScope).toggle(image.id);
    };
    const selectRange = () => {
        const grid = selfRef.current?.closest<HTMLElement>("[data-gallery-grid]");
        if (!grid) return;
        setActiveGalleryScope(selectionScope);
        const { anchorId, select } = getGallerySelectionState(selectionScope);
        const ids = idsBetween(grid, anchorId, image.id);
        select(ids, anchorId !== null && ids.includes(anchorId) ? anchorId : image.id);
    };
    const inSelectionMode = () => getGallerySelectionState(selectionScope).selectionMode;

    const onLoad = () => {
        selfRef.current?.classList.remove("opacity-0");
        selfRef.current?.clientHeight;
    };
    const cardContent = (
        <div className="content-card content-card-strong flex flex-col items-center rounded-xl hover:cursor-pointer">
            <Image
                src={externalSrc ?? `/apilocal/image/hash/${encodeURIComponent(hash)}/thumb`}
                // The image optimizer has no cookies to load external files with.
                unoptimized={externalSrc !== undefined || skipsOptimizer(image)}
                alt={label}
                className={`w-full h-auto ${filename ? "rounded-t-xl" : "rounded-xl"}`}
                width={width}
                height={height}
                onLoad={onLoad}
                draggable={false}
            />
            {filename && <span className="px-2 max-w-[20ch] truncate leading-6">{filename}</span>}
        </div>
    );

    return (
        <div
            ref={selfRef}
            data-gallery-image-id={image.id}
            data-gallery-selection-scope={selectionScope}
            className={`relative rounded-xl ${selected ? "gallery-selection-outline" : ""} ${className ?? ""}`}
            draggable={externalSrc === undefined}
            onDragStart={(event) => {
                if (inSelectionMode()) return event.preventDefault();
                const grid = selfRef.current?.closest("[data-gallery-grid]");
                const visibleIds = new Set(Array.from(grid?.querySelectorAll<HTMLElement>("[data-gallery-image-id]") ?? []).map((card) => Number(card.dataset.galleryImageId)));
                setActiveGalleryScope(selectionScope);
                const ids = selected ? getGallerySelectionState(selectionScope).selectedIds.filter((id) => visibleIds.has(id)) : [image.id];
                setDragging(ids);
                event.dataTransfer.setData(GALLERY_IMAGES_MIME, JSON.stringify(ids));
                event.dataTransfer.setData(GALLERY_SOURCE_SCOPE_MIME, selectionScope);
                if (dragSourceBoardId !== undefined) event.dataTransfer.setData(GALLERY_SOURCE_BOARD_MIME, String(dragSourceBoardId));
                event.dataTransfer.effectAllowed = "copy";
                if (ids.length > 1) {
                    const sources = ids.slice(0, 3).map((id) => {
                        const card = grid?.querySelector<HTMLElement>(`[data-gallery-image-id="${id}"]`);
                        return card?.querySelector("img")?.currentSrc || card?.querySelector("img")?.src;
                    }).filter((src): src is string => !!src);
                    if (sources.length) {
                        const preview = document.createElement("div");
                        preview.setAttribute("aria-hidden", "true");
                        Object.assign(preview.style, { position: "fixed", left: "-1000px", top: "0", width: "112px", height: "88px", pointerEvents: "none" });
                        sources.forEach((src, index) => {
                            const tile = document.createElement("div");
                            Object.assign(tile.style, { position: "absolute", left: `${index * 8}px`, top: `${index * 6}px`, width: "88px", height: "64px", overflow: "hidden", border: "2px solid white", borderRadius: "9px", background: "#e5e7eb", boxShadow: "0 3px 10px rgba(0,0,0,.28)" });
                            const thumb = document.createElement("img");
                            thumb.src = src;
                            Object.assign(thumb.style, { width: "100%", height: "100%", objectFit: "cover" });
                            tile.appendChild(thumb);
                            preview.appendChild(tile);
                        });
                        const count = document.createElement("span");
                        count.textContent = String(ids.length);
                        Object.assign(count.style, { position: "absolute", right: "0", bottom: "0", display: "grid", placeItems: "center", minWidth: "28px", height: "28px", padding: "0 6px", borderRadius: "999px", background: "#20242c", color: "white", font: "600 14px sans-serif", boxShadow: "0 2px 7px rgba(0,0,0,.35)" });
                        preview.appendChild(count);
                        document.body.appendChild(preview);
                        dragPreviewRef.current = preview;
                        event.dataTransfer.setDragImage(preview, 30, 30);
                    }
                }
            }}
            onDragEnd={() => {
                setDragging([]);
                dragPreviewRef.current?.remove();
                dragPreviewRef.current = null;
            }}
            style={style}
            // The grid handles clicks that select with the mouse.
            onClick={() => inSelectionMode() ? toggleSelection() : activateImage()}
            role="button"
            tabIndex={0}
            aria-pressed={selected}
            onKeyDown={(event) => {
                if (event.key === "Enter" || event.key === " ") {
                    event.preventDefault();
                    if (event.shiftKey) selectRange();
                    else if (event.ctrlKey || event.metaKey || inSelectionMode()) toggleSelection();
                    else activateImage();
                }
            }}
        >
            <PerspectiveCard>{cardContent}</PerspectiveCard>
            <span aria-hidden="true" className="top-2 left-2 z-20 absolute flex justify-center items-center shadow-md border-2 rounded-full size-7 pointer-events-none gallery-selection-check">
                {selected && <Check size={16} />}
            </span>
            {action && <div className="absolute right-2 top-2 z-20" onClick={(event) => event.stopPropagation()} onKeyDown={(event) => event.stopPropagation()}>{action}</div>}
        </div>
    );
};

const sameProps = (a: object, b: object, same: (a: unknown, b: unknown) => boolean) => {
    const keys = Object.keys(a);
    return keys.length === Object.keys(b).length &&
        keys.every((key) => same(a[key as keyof typeof a], b[key as keyof typeof b]));
};

/** Actions are made again for every card whenever the grid changes, but are mostly equal. */
const sameAction = (a: unknown, b: unknown): boolean => Object.is(a, b) ||
    (Array.isArray(a) && Array.isArray(b) && a.length === b.length && a.every((child, index) => sameAction(child, b[index]))) ||
    (isValidElement(a) && isValidElement(b) && a.type === b.type && a.key === b.key && sameProps(a.props as object, b.props as object, sameAction));

/** Long galleries are slow if every card is drawn again for each page. */
export default memo(ImageCard, ({ action, ...before }, { action: nextAction, ...after }) =>
    sameProps(before, after, Object.is) && sameAction(action, nextAction));
