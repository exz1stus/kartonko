"use client";

import { ReactNode, Ref, useState } from "react";
import { ImageMetadata } from "@/lib/api/generated/model";
import GalleryImageGrid from "./GalleryImageGrid";
import ImagePreview from "./ImagePreview";
import DragDropZone from "@/components/UploadImage/DragDropZone";
import useFastUpload from "@/hooks/useFastUpload";
import usePreUpload from "@/hooks/usePreUpload";
import { UploadIntent } from "@/lib/image/uploadIntent";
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

/** Uploaded images. A click shows one large, and dropped files are uploaded. */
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
            <GalleryImageGrid
                gridRef={gridRef}
                images={images}
                renderAction={renderAction}
                onImageClick={setPreview}
                dragSourceBoardId={dragSourceBoardId}
                selectionScope={selectionScope}
            />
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
