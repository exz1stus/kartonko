"use client";

import { LoaderCircle } from "lucide-react";
import { useTranslations } from "@/contexts/LocaleContext";
import { UploadPreview } from "@/hooks/useUploadPreviews";

/** A dropped file, until the gallery has the uploaded image. */
export default function UploadPreviewCard({ preview }: { preview: UploadPreview }) {
    const { t } = useTranslations();
    const uploading = preview.imageId === undefined;
    return (
        <div aria-busy={uploading} className="relative rounded-xl overflow-hidden content-card content-card-strong">
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src={preview.url} alt={t("upload.yourImage")} draggable={false} style={{ aspectRatio: 1 / preview.ratio }} className={`w-full h-auto transition-opacity ${uploading ? "opacity-60" : ""}`} />
            {uploading && <LoaderCircle aria-hidden="true" className="top-2 right-2 absolute drop-shadow-md text-white animate-spin" />}
        </div>
    );
}
