"use client";

import { MouseEvent, ReactNode, Ref, useState } from "react";
import { useRouter } from "next/navigation";
import { ImageMetadata } from "@/lib/api/generated/model";
import GalleryImageGrid from "./GalleryImageGrid";
import ImagePreview from "./ImagePreview";
import DragDropZone from "@/components/UploadImage/DragDropZone";
import useFastUpload from "@/hooks/useFastUpload";
import usePreUpload from "@/hooks/usePreUpload";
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
    /** A button in the preview of an image. */
    previewAction?: (image: ImageMetadata, close: () => void) => ReactNode;
    dropIntent?: UploadIntent;
    onImagesDropped?: (imageIds: number[], sourceBoardId?: number, sourceScope?: string) => void;
    dragSourceBoardId?: number;
    selectionScope: string;
    gridRef?: Ref<HTMLDivElement>;
}

/** Uploaded images. A click shows one large, a right-click opens its page, and dropped files are uploaded. */
export default function InfiniteImageGrid({
    images,
    loading,
    reachedEnd,
    error,
    retry,
    sentinelRef,
    emptyMessage,
    renderAction,
    previewAction,
    dropIntent,
    onImagesDropped,
    dragSourceBoardId,
    selectionScope,
    gridRef,
}: Props) {
    const { t } = useTranslations();
    const queueFiles = usePreUpload();
    const uploadNow = useFastUpload();
    const [preview, setPreview] = useState<ImageMetadata | null>(null);
    const close = () => setPreview(null);
    const router = useRouter();
    const openPage = (event: MouseEvent) => {
        // The menu of the browser is still there with Shift, the menu key or a long press.
        if (event.button !== 2 || event.shiftKey) return;
        const card = (event.target as HTMLElement).closest<HTMLElement>("[data-gallery-image-id]");
        const image = card && images.find(({ id }) => id === Number(card.dataset.galleryImageId));
        if (!image) return;
        event.preventDefault();
        router.push(imagePath(image));
    };
    return (
        <DragDropZone
            onFilesDropped={(files, fast) => void (fast ? uploadNow : queueFiles)(files, dropIntent)}
            onImagesDropped={onImagesDropped}
            className="min-h-full"
            label={
                dropIntent?.actions?.length
                    ? t("gallery.uploadAddBoard")
                    : t("gallery.dropFiles")
            }
        >
            <div onContextMenu={openPage}>
                <GalleryImageGrid
                    gridRef={gridRef}
                    images={images}
                    renderAction={renderAction}
                    onImageClick={setPreview}
                    dragSourceBoardId={dragSourceBoardId}
                    selectionScope={selectionScope}
                />
            </div>
            {/* One row that is always there, so that nothing moves when its text changes. */}
            <div role={error ? "alert" : "status"} className="flex justify-center items-center px-4 h-16 text-muted-foreground text-center">
                {error ? <p className="text-red-500 truncate">{error} <button type="button" onClick={retry} className="underline">{t("common.retry")}</button></p>
                    : loading ? t("common.loading")
                    : images.length === 0 && emptyMessage}
            </div>
            {!reachedEnd && !error && <div ref={sentinelRef} className="h-1" />}
            {preview && <ImagePreview image={preview} action={previewAction?.(preview, close)} onClose={close} />}
        </DragDropZone>
    );
}
