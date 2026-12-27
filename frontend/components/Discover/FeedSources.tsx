"use client";

import { useState } from "react";
import { RefreshCw, X } from "lucide-react";
import { useTranslations } from "@/contexts/LocaleContext";
import { DiscoverSource } from "@/lib/api/generated/model";
import { originOf } from "./integrations";
import SourceIcon from "./SourceIcon";
import { dangerButton, iconButton, list, row, secondaryButton } from "@/components/controls";

interface Props {
    sources: DiscoverSource[];
    onRemove: (source: DiscoverSource) => Promise<void>;
    onSync: (source: DiscoverSource) => void;
}

/** What is in the feed. Something that was added in two ways is only shown once in the feed, but both are here. */
export default function FeedSources({ sources, onRemove, onSync }: Props) {
    const { t } = useTranslations();
    const [confirming, setConfirming] = useState<number | null>(null);

    if (sources.length === 0) return <p className="text-muted-foreground text-sm">{t("discover.nothingAdded")}</p>;
    return (
        <ul className={list}>
            {sources.map((source) => {
                const origin = originOf(source);
                const warning = origin?.provider.removeWarning;
                const shown = sources.find(({ id }) => id === source.duplicate_of);
                const shownFrom = shown && originOf(shown);
                const syncLabel = t("sync.settings", { name: source.title });
                const label = t("discover.remove", { name: source.title });
                return (
                    <li key={source.id}>
                        <div className={`min-h-14 ${row}`}>
                            <SourceIcon source={source} className={`size-8 ${shown ? "opacity-50" : ""}`} />
                            <div className="flex-1 min-w-0">
                                <p className={`text-sm truncate ${shown ? "text-muted-foreground" : ""}`}>{source.title}</p>
                                {origin && (
                                    <p className="text-muted-foreground text-xs">
                                        {t(`discover.${origin.integration.id}`)} · {shownFrom
                                            ? t("discover.duplicate", { name: t(`discover.${shownFrom.integration.id}`) })
                                            : t(`discover.${origin.provider.kind}`)}
                                    </p>
                                )}
                            </div>
                            {/* A duplicate would add everything twice. */}
                            {!(shown && !source.sync) && (
                                <button type="button" aria-label={syncLabel} title={source.sync?.last_error || syncLabel} onClick={() => onSync(source)} className={`${secondaryButton} ${source.sync?.last_error ? "text-red-500" : ""}`}>
                                    <RefreshCw size={14} /> {t(source.sync?.last_error ? "sync.short.failed" : source.sync?.enabled ? "sync.short.on" : source.sync ? "sync.short.paused" : "sync.short.off")}
                                </button>
                            )}
                            <button type="button" aria-label={label} title={label} onClick={() => warning ? setConfirming(source.id) : void onRemove(source)} className={iconButton}><X size={16} /></button>
                        </div>
                        {warning && confirming === source.id && (
                            <div role="alert" className="space-y-3 px-3 pb-3 text-sm">
                                <p>{t(warning)}</p>
                                <div className="flex gap-2">
                                    <button type="button" onClick={() => void onRemove(source)} className={dangerButton}>{t("common.remove")}</button>
                                    <button type="button" onClick={() => setConfirming(null)} className={secondaryButton}>{t("common.cancel")}</button>
                                </div>
                            </div>
                        )}
                    </li>
                );
            })}
        </ul>
    );
}
