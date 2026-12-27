"use client";

import { useEffect, useRef } from "react";
import { ExternalLink, Upload, X } from "lucide-react";
import TimeField from "@/components/TimeField";
import { useTranslations } from "@/contexts/LocaleContext";
import { DiscoverItem, DiscoverSource } from "@/lib/api/generated/model";
import SourceIcon from "./SourceIcon";
import { iconButton, primaryButton, secondaryButton } from "./styles";
import UploadedLink from "./UploadedLink";

interface Props {
    item: DiscoverItem;
    source: DiscoverSource;
    src: string;
    /** ID of an uploaded image that looks the same. */
    uploadedAs?: number;
    onUpload: () => void;
    onClose: () => void;
}

/** Shows an item large, with the text of its post. */
export default function DiscoverPreview({ item, source, src, uploadedAs, onUpload, onClose }: Props) {
    const { t } = useTranslations();
    const imageId = item.image_id ?? uploadedAs;
    const dialogRef = useRef<HTMLDialogElement>(null);

    useEffect(() => dialogRef.current?.showModal(), []);

    return (
        <dialog
            ref={dialogRef}
            aria-label={t("discover.item", { id: item.id })}
            onClose={onClose}
            onClick={(event) => event.target === dialogRef.current && onClose()}
            className="bg-surface-0 backdrop:bg-black/70 m-auto border border-surface-20 rounded-2xl max-w-[min(56rem,95vw)] text-foreground"
        >
            <div className="flex flex-col gap-4 p-4">
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img src={src} alt={item.caption} width={item.width} height={item.height} className="mx-auto rounded-lg w-auto max-w-full h-auto max-h-[70vh] object-contain" />
                {item.caption && <p className="max-h-32 overflow-y-auto text-sm break-words whitespace-pre-line">{item.caption}</p>}
                <div className="flex flex-wrap items-center gap-x-4 gap-y-3 text-sm">
                    <span className="inline-flex items-center gap-2 min-w-0"><SourceIcon source={source} /><span className="truncate">{source.title}</span></span>
                    <TimeField time={item.posted_at} />
                    {imageId && <UploadedLink imageId={imageId} certain={!!item.image_id} withText />}
                    <div className="flex flex-wrap items-center gap-2 ml-auto">
                        {item.url && <a href={item.url} target="_blank" rel="noreferrer" className={secondaryButton}><ExternalLink size={16} />{t("discover.openPost")}</a>}
                        <button type="button" onClick={onUpload} className={primaryButton}><Upload size={16} />{t("discover.toUpload")}</button>
                        <button type="button" autoFocus aria-label={t("discover.close")} title={t("discover.close")} onClick={onClose} className={iconButton}><X size={18} /></button>
                    </div>
                </div>
            </div>
        </dialog>
    );
}
