"use client";

import { useEffect, useRef } from "react";
import { ExternalLink, X } from "lucide-react";
import TimeField from "@/components/TimeField";
import { useTranslations } from "@/contexts/LocaleContext";
import { DiscoverItem } from "@/lib/api/generated/model";

/** Shows an item large, with the text of its post. */
export default function DiscoverPreview({ item, src, onClose }: { item: DiscoverItem; src: string; onClose: () => void }) {
    const { t } = useTranslations();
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
            <div className="flex flex-col gap-3 p-4">
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img src={src} alt={item.caption} width={item.width} height={item.height} className="mx-auto rounded-lg w-auto max-w-full h-auto max-h-[70vh] object-contain" />
                {item.caption && <p className="max-h-32 overflow-y-auto text-sm break-words whitespace-pre-line">{item.caption}</p>}
                <div className="flex items-center gap-4 text-sm">
                    <TimeField time={item.posted_at} />
                    <a href={item.url} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 underline"><ExternalLink size={14} />{t("discover.openPost")}</a>
                    <button type="button" autoFocus onClick={onClose} className="inline-flex items-center gap-1 ml-auto"><X size={16} />{t("discover.close")}</button>
                </div>
            </div>
        </dialog>
    );
}
