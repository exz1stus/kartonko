"use client";

import { Download, ExternalLink, Link2 } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { useTranslations } from "@/contexts/LocaleContext";
import { copyText } from "@/lib/copyText";

interface Props {
    source: string;
    filename: string;
    format: string;
}

export default function ImageActions({ source, filename, format }: Props) {
    const { t } = useTranslations();
    const downloadName = filename.toLowerCase().endsWith(`.${format}`)
        ? filename
        : `${filename}.${format}`;

    const copyLink = async () => {
        if (await copyText(window.location.href)) toast.success(t("image.linkCopied"));
        else toast.error(t("image.copyFailed"));
    };

    return (
        <div className="flex gap-2">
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
        </div>
    );
}
