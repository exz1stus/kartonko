"use client";

import { Brush, Download, ExternalLink, Images, Link2 } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { toast } from "sonner";
import PhotopeaEditor from "@/components/PhotopeaEditor";
import { Button } from "@/components/ui/button";
import { useTranslations } from "@/contexts/LocaleContext";
import { similarImagesPath } from "@/lib/image/similar";
import { copyText } from "@/lib/copyText";
import { imagePath } from "@/lib/image/imagePath";
import type { ImageMetadata } from "@/lib/api/generated/model";

interface Props {
    image: ImageMetadata;
    /** Whether similar images can be looked up. */
    canSearch: boolean;
    source: string;
    filename: string;
    format: string;
    tags: string[];
    canUpload: boolean;
    canReplace: boolean;
}

export default function ImageActions({ image, canSearch, source, filename, format, tags, canUpload, canReplace }: Props) {
    const { t } = useTranslations();
    const [editing, setEditing] = useState(false);
    const downloadName = filename.toLowerCase().endsWith(`.${format}`)
        ? filename
        : `${filename}.${format}`;

    const copyLink = async () => {
        if (await copyText(new URL(imagePath(image), window.location.href).href)) toast.success(t("image.linkCopied"), { description: image.visibility === "private" ? t("visibility.private.help") : undefined });
        else toast.error(t("image.copyFailed"));
    };

    return (
        <div className="flex flex-wrap gap-2">
            <Button asChild className="flex-1">
                <a href={source} download={downloadName}>
                    <Download /> {t("image.download")}
                </a>
            </Button>
            <Button
                variant="outline"
                size="icon"
                onClick={() => void copyLink()}
                aria-label={t("image.copyLink")}
                title={t("image.copyLink")}
            >
                <Link2 />
            </Button>
            <Button asChild variant="outline" size="icon">
                <a
                    href={source}
                    target="_blank"
                    rel="noreferrer"
                    aria-label={t("image.openOriginal")}
                    title={t("image.openOriginal")}
                >
                    <ExternalLink />
                </a>
            </Button>
            {canSearch && <Button asChild variant="outline" className="w-full">
                <Link href={similarImagesPath(image.id)}>
                    <Images /> {t("search.similar")}
                </Link>
            </Button>}
            {/* Edits are saved as PNG, which would drop a GIF's animation. */}
            {canUpload && format !== "gif" && (
                <Button
                    variant="outline"
                    className="w-full"
                    onClick={() => setEditing(true)}
                >
                    <Brush /> {t("image.editInPhotopea")}
                </Button>
            )}
            {editing && (
                <PhotopeaEditor
                    imageId={image.id}
                    source={source}
                    filename={filename}
                    tags={tags}
                    canReplace={canReplace}
                    onClose={() => setEditing(false)}
                />
            )}
        </div>
    );
}
