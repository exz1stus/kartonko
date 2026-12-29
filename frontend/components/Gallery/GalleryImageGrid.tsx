"use client";

import { ReactNode, Ref, useCallback, useLayoutEffect, useRef } from "react";
import { ImageMetadata } from "@/lib/api/generated/model";
import Masonry, { MasonryItem } from "@/components/template/Masonry";
import ImageCard from "./ImageCard";
import SelectionArea from "./SelectionArea";

interface Props {
    images: ImageMetadata[];
    getKey?: (image: ImageMetadata, index: number) => string;
    renderAction?: (image: ImageMetadata, index: number) => ReactNode;
    onImageClick: (image: ImageMetadata) => void;
    dragSourceBoardId?: number;
    selectionScope: string;
    /** For images that are not uploaded. */
    getExternalSrc?: (image: ImageMetadata) => string;
    gridRef?: Ref<HTMLDivElement>;
    /** Shown before the images. They cannot be selected. */
    leading?: MasonryItem[];
}

export default function GalleryImageGrid({ images, getKey, renderAction, onImageClick, dragSourceBoardId, selectionScope, getExternalSrc, gridRef, leading = [] }: Props) {
    // Cards get functions that stay the same, so that they are only drawn again
    // when something about their image changed.
    const latest = useRef(onImageClick);
    useLayoutEffect(() => { latest.current = onImageClick; });
    const click = useCallback((image: ImageMetadata) => latest.current(image), []);
    const masonryItems: MasonryItem[] = images.map((image, index) => ({
        key: getKey?.(image, index) ?? (image.id > 0 ? String(image.id) : `${image.filename}-${index}`),
        ratio: image.height / image.width,
        // ImageCard's filename is one line with leading-6, if there is one.
        extraHeightPx: image.filename ? 24 : 0,
        item: <ImageCard image={image} action={renderAction?.(image, index)} onClick={click} dragSourceBoardId={dragSourceBoardId} selectionScope={selectionScope} externalSrc={getExternalSrc?.(image)} />,
    }));

    return <SelectionArea scope={selectionScope} gridRef={gridRef} className="flex justify-center p-4">
        <Masonry items={[...leading, ...masonryItems]} colWidthPx={180} maxColWidthPx={320} minCols={2} />
    </SelectionArea>;
}
