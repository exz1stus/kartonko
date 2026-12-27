"use client";

import { ExternalLink } from "lucide-react";
import TimeField from "@/components/TimeField";
import { useTranslations } from "@/contexts/LocaleContext";
import type { ImageOrigin } from "@/lib/api/generated/model";
import { providerName } from "@/lib/discover/providers";

/** Where an image was found. */
export default function ImageOrigins({ origins }: { origins: ImageOrigin[] }) {
    const { t } = useTranslations();
    if (origins.length === 0) return null;
    return (
        <section className="flex flex-col gap-2">
            <h2 className="font-semibold text-sm">{t("origin.title")}</h2>
            <ul className="flex flex-col gap-3 text-sm">
                {origins.map((origin, index) => {
                    const name = origin.title || t(providerName(origin.provider));
                    return (
                        <li key={index} className="flex flex-col gap-0.5 min-w-0">
                            {origin.url
                                ? <a href={origin.url} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1.5 min-w-0 hover:underline"><span className="truncate">{name}</span><ExternalLink size={14} aria-hidden="true" className="shrink-0" /></a>
                                : <span className="truncate">{name}</span>}
                            {origin.caption && <p className="text-muted-foreground line-clamp-4 break-words whitespace-pre-wrap">{origin.caption}</p>}
                            <p className="flex flex-wrap gap-x-2 text-muted-foreground text-xs">
                                <span>{t(providerName(origin.provider))}</span>
                                {origin.posted_at && <TimeField time={origin.posted_at} />}
                                {!origin.public && <span>{t("origin.onlyYou")}</span>}
                            </p>
                        </li>
                    );
                })}
            </ul>
        </section>
    );
}
