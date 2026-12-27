"use client";

import { ExternalLink, Upload } from "lucide-react";
import PreviewDialog from "@/components/PreviewDialog";
import TimeField from "@/components/TimeField";
import { primaryButton, secondaryButton } from "@/components/controls";
import { useTranslations } from "@/contexts/LocaleContext";
import { DiscoverItem, DiscoverSource } from "@/lib/api/generated/model";
import SourceIcon from "./SourceIcon";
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
    return (
        <PreviewDialog
            label={t("discover.item", { id: item.id })}
            src={src}
            alt={item.caption}
            width={item.width}
            height={item.height}
            onClose={onClose}
            text={item.caption && <p className="max-h-32 overflow-y-auto text-sm break-words whitespace-pre-line">{item.caption}</p>}
            details={<>
                <span className="inline-flex items-center gap-2 min-w-0"><SourceIcon source={source} /><span className="truncate">{source.title}</span></span>
                <TimeField time={item.posted_at} />
                {imageId && <UploadedLink imageId={imageId} certain={!!item.image_id} withText />}
            </>}
            actions={<>
                {item.url && <a href={item.url} target="_blank" rel="noreferrer" className={secondaryButton}><ExternalLink size={16} />{t("discover.openPost")}</a>}
                <button type="button" onClick={onUpload} className={primaryButton}><Upload size={16} />{t("discover.toUpload")}</button>
            </>}
        />
    );
}
