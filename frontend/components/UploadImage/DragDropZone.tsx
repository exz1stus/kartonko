"use client";

import { useState, DragEvent } from "react";
import { draggedKind } from "@/lib/image/dragSource";
import { readDroppedLink } from "@/lib/image/droppedLink";
import { readLinkedFile, rememberLink } from "@/lib/image/linkedFile";
import { readDraggedImageIds, readDraggedSourceBoardId, readDraggedSourceScope } from "@/lib/image/galleryDrag";
import { readDroppedFiles } from "@/lib/image/folderFiles";
import { useTranslations } from "@/contexts/LocaleContext";
import { toast } from "sonner";

interface DragDropZoneProps {
    children: React.ReactNode;
    /** Also gets images and links of other websites. `fast` if Shift was held: upload at once, without the upload page. */
    onFilesDropped: (files: File[], fast: boolean) => void;
    onImagesDropped?: (imageIds: number[], sourceBoardId?: number, sourceScope?: string) => void;
    className?: string;
    label?: string;
}

const DragDropZone = ({ children, onFilesDropped, onImagesDropped, className = "h-full", label = "Drop images" }: DragDropZoneProps) => {
    const [dragOver, setDragOver] = useState(false);
    const [fast, setFast] = useState(false);
    const { t } = useTranslations();

    const accepts = (event: DragEvent<HTMLDivElement>) =>
        draggedKind(event.dataTransfer) === "images" ? onImagesDropped !== undefined : draggedKind(event.dataTransfer) === "files";

    const getLinked = async (link: NonNullable<ReturnType<typeof readDroppedLink>>) => {
        const toastId = toast.loading(t("upload.linkReading"));
        try {
            const file = await readLinkedFile(link);
            if (file) toast.dismiss(toastId);
            else toast.error(t("upload.linkEmpty"), { id: toastId });
            return file;
        } catch (error) {
            toast.error(t("upload.linkFailed", { error: error instanceof Error ? error.message : String(error) }), { id: toastId });
        }
    };

    const handleDragOver = (e: DragEvent<HTMLDivElement>) => {
        if (!accepts(e)) return;
        e.preventDefault();
        e.stopPropagation();
        e.dataTransfer.dropEffect = "copy";
        setDragOver(true);
        setFast(e.shiftKey && draggedKind(e.dataTransfer) === "files");
    };

    const handleDragLeave = (e: DragEvent<HTMLDivElement>) => {
        if (!dragOver) return;
        if (e.currentTarget.contains(e.relatedTarget as Node)) return;
        e.preventDefault();
        e.stopPropagation();
        setDragOver(false);
    };

    const handleDrop = (e: DragEvent<HTMLDivElement>) => {
        if (!accepts(e)) return;
        e.preventDefault();
        e.stopPropagation();
        setDragOver(false);

        const { shiftKey } = e;
        const imageIds = readDraggedImageIds(e.dataTransfer);
        // Read now, because the browser clears it afterwards.
        const link = readDroppedLink(e.dataTransfer, window.location.origin);
        if (imageIds.length > 0 && onImagesDropped) {
            onImagesDropped(imageIds, readDraggedSourceBoardId(e.dataTransfer), readDraggedSourceScope(e.dataTransfer));
        } else if (e.dataTransfer.files.length > 0) {
            readDroppedFiles(e.dataTransfer).then((files) => {
                // Some browsers add the file to a dragged image of a website.
                if (link && files.length === 1) rememberLink(files[0], link);
                onFilesDropped(files, shiftKey);
            }, (error) => {
                console.error(error);
                toast.error(t("upload.folderFailed"));
            });
        } else if (link) {
            void getLinked(link).then((file) => { if (file) onFilesDropped([file], shiftKey); });
        }
    };

    return (
        <div
            data-drop-zone
            onDragOver={handleDragOver}
            onDragLeave={handleDragLeave}
            onDrop={handleDrop}
            className={`relative w-full border-2 transition ${className}
                ${dragOver ? "border-dashed border-primary-10 bg-primary-10/20" : "border-transparent"}
            `}
        >
            {children}

            {dragOver && (
                <div className="absolute inset-0 flex justify-center items-center pointer-events-none">
                    <span className="font-semibold text-lg">{fast ? t("upload.dropFast") : label}</span>
                </div>
            )}
        </div>
    );
};

export default DragDropZone;
