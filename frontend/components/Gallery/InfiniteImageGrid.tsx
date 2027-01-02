"use client";

import { SEARCH_OFFLINE } from "@/lib/api/error";
import { MouseEvent, ReactNode, Ref, useEffect } from "react";
import { useRouter } from "next/navigation";
import { ImageMetadata } from "@/lib/api/generated/model";
import GalleryImageGrid from "./GalleryImageGrid";
import UploadPreviewCard from "./UploadPreviewCard";
import DragDropZone from "@/components/UploadImage/DragDropZone";
import useFastUpload from "@/hooks/useFastUpload";
import usePreUpload from "@/hooks/usePreUpload";
import useUploadPreviews, { discardPreviews } from "@/hooks/useUploadPreviews";
import { useShallow } from "zustand/react/shallow";
import { UploadIntent } from "@/lib/image/uploadIntent";
import { imagePath } from "@/lib/image/imagePath";
import { useTranslations } from "@/contexts/LocaleContext";

interface Props {
    images: ImageMetadata[];
    loading: boolean;
    reachedEnd: boolean;
    error: string | null;
    retry: () => void;
    sentinelRef: Ref<HTMLDivElement>;
    emptyMessage: string;
    renderAction?: (image: ImageMetadata, index: number) => ReactNode;
    dropIntent?: UploadIntent;
    onImagesDropped?: (imageIds: number[], sourceBoardId?: number, sourceScope?: string) => void;
    dragSourceBoardId?: number;
    selectionScope: string;
    gridRef?: Ref<HTMLDivElement>;
}

/** Uploaded images. A click opens the page of one, and dropped files are uploaded. */
export default function InfiniteImageGrid({
    images,
    loading,
    reachedEnd,
    error,
    retry,
    sentinelRef,
    emptyMessage,
    renderAction,
    dropIntent,
    onImagesDropped,
    dragSourceBoardId,
    selectionScope,
    gridRef,
}: Props) {
    const { t } = useTranslations();
    const queueFiles = usePreUpload();
    const uploadNow = useFastUpload();
    const router = useRouter();
    const place = `${selectionScope} ${JSON.stringify(dropIntent ?? {})}`;
    const previews = useUploadPreviews(useShallow((state) => state.previews.filter((preview) => preview.place === place)));
    const isShown = ({ imageId, hash }: { imageId?: number; hash?: string }) => images.some((image) => image.id === imageId || image.hash === hash);
    useEffect(() => {
        discardPreviews(previews.filter(isShown).map(({ id }) => id));
        // eslint-disable-next-line react-hooks/exhaustive-deps -- isShown only depends on images.
    }, [images, previews]);
    const openPage = (image: ImageMetadata) => router.push(imagePath(image));
    const onContextMenu = (event: MouseEvent) => {
        // The menu of the browser is still there with Shift, the menu key or a long press.
        if (event.button !== 2 || event.shiftKey) return;
        const card = (event.target as HTMLElement).closest<HTMLElement>("[data-gallery-image-id]");
        const image = card && images.find(({ id }) => id === Number(card.dataset.galleryImageId));
        if (!image) return;
        event.preventDefault();
        openPage(image);
    };
    return (
        <DragDropZone
            onFilesDropped={(files, fast) => void (fast ? uploadNow(files, dropIntent, place) : queueFiles(files, dropIntent))}
            onImagesDropped={onImagesDropped}
            className="min-h-full"
            label={
                dropIntent?.actions?.length
                    ? t("gallery.uploadAddBoard")
                    : t("gallery.dropFiles")
            }
        >
            <div onContextMenu={onContextMenu}>
                <GalleryImageGrid
                    gridRef={gridRef}
                    leading={previews.filter((preview) => !isShown(preview)).map((preview) => ({
                        key: preview.id, ratio: preview.ratio, item: <UploadPreviewCard preview={preview} />,
                    }))}
                    images={images}
                    renderAction={renderAction}
                    onImageClick={openPage}
                    dragSourceBoardId={dragSourceBoardId}
                    selectionScope={selectionScope}
                />
            </div>
            {/* One row that is always there, so that nothing moves when its text changes. */}
            <div role={error ? "alert" : "status"} className="flex justify-center items-center px-4 h-16 text-muted-foreground text-center">
                {error ? <p className="text-red-500 truncate">{error === SEARCH_OFFLINE ? t("search.offline") : error} <button type="button" onClick={retry} className="underline">{t("common.retry")}</button></p>
                    : loading ? t("common.loading")
                    : images.length === 0 && previews.length === 0 && emptyMessage}
            </div>
            {!reachedEnd && !error && <div ref={sentinelRef} className="h-1" />}
        </DragDropZone>
    );
}
