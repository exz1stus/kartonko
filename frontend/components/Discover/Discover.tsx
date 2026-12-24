"use client";

import { useCallback, useEffect, useState } from "react";
import { SlidersHorizontal } from "lucide-react";
import { useTranslations } from "@/contexts/LocaleContext";
import { getDiscoverFeed, listDiscoverSources } from "@/lib/api/generated/client";
import { DiscoverFeed as FeedSettings, DiscoverSource } from "@/lib/api/generated/model";
import { recall, remember } from "@/lib/gallery/memory";
import ConstructFeed from "./ConstructFeed";
import DiscoverFeed from "./DiscoverFeed";
import SourceIcon from "./SourceIcon";

const ACTIVE_KEY = "discover:active";

const chip = (active: boolean) =>
    `inline-flex h-10 shrink-0 items-center gap-2 rounded-xl border px-3 text-sm transition cursor-pointer ${active ? "gallery-selection-toggle-selected" : "border-surface-30 hover:bg-surface-20"}`;

/** The feed that the user constructed, or one of its sources. */
export default function Discover() {
    const { t } = useTranslations();
    const [feed, setFeed] = useState<FeedSettings | null>(null);
    const [sources, setSources] = useState<DiscoverSource[] | null>(null);
    const [error, setError] = useState<string | null>(null);
    /** Null shows the whole feed. */
    const [activeId, setActiveId] = useState<number | null>(() => recall<number>(ACTIVE_KEY) ?? null);
    const show = (id: number | null) => {
        setActiveId(id);
        remember(ACTIVE_KEY, id);
    };
    const [constructing, setConstructing] = useState(false);
    const active = sources?.find((source) => source.id === activeId);
    const shown = active ? [active] : sources ?? [];

    const load = useCallback(async () => {
        try {
            const [settings, loaded] = await Promise.all([getDiscoverFeed(), listDiscoverSources()]);
            setFeed(settings);
            setSources(loaded);
            setError(null);
        } catch (cause) {
            setError(cause instanceof Error ? cause.message : String(cause));
        }
    }, []);

    useEffect(() => {
        // eslint-disable-next-line react-hooks/set-state-in-effect -- Only after the request.
        void load();
        // Sources can also change elsewhere, such as in Telegram.
        const onVisibility = () => {
            if (!document.hidden) void load();
        };
        document.addEventListener("visibilitychange", onVisibility);
        return () => document.removeEventListener("visibilitychange", onVisibility);
    }, [load]);

    const constructButton = (
        <button type="button" aria-label={t("discover.construct")} title={t("discover.construct")} onClick={() => setConstructing(true)} className={chip(false)}>
            <SlidersHorizontal size={16} /><span className={sources?.length ? "hidden sm:inline" : ""}>{t("discover.construct")}</span>
        </button>
    );

    return (
        <div className="flex flex-col h-full">
            {feed && !!sources?.length && (
                <div className="flex items-center gap-2 p-4 border-surface-20 border-b shrink-0">
                    <button type="button" aria-pressed={!active} title={feed.name || undefined} onClick={() => show(null)} className={chip(!active)}>
                        <span className="max-w-32 sm:max-w-48 font-medium truncate">{feed.name || t("discover.defaultName")}</span>
                    </button>
                    <div
                        role="group"
                        aria-label={t("discover.sources")}
                        // Lets a normal mouse wheel scroll it sideways.
                        onWheel={(event) => { if (!event.deltaX) event.currentTarget.scrollLeft += event.deltaY; }}
                        className="flex flex-1 gap-2 px-2 border-surface-20 border-x min-w-0 overflow-x-auto [scrollbar-width:thin]"
                    >
                        {sources.map((source) => (
                            <button key={source.id} type="button" aria-pressed={source === active} title={source.title} onClick={() => show(source.id)} className={chip(source === active)}>
                                <SourceIcon source={source} />
                                <span className="max-w-48 truncate">{source.title}</span>
                            </button>
                        ))}
                    </div>
                    {constructButton}
                </div>
            )}
            {error && <p role="alert" className="p-6 text-red-500 text-center">{error}</p>}
            {!error && sources === null && <p role="status" className="p-6 text-muted-foreground text-center">{t("common.loading")}</p>}
            {sources?.length === 0 && (
                <div className="flex flex-col items-center gap-4 p-6 text-muted-foreground text-center">
                    <p>{t("discover.empty")}</p>
                    {constructButton}
                </div>
            )}
            {shown.length > 0 && <DiscoverFeed key={shown.map(({ id }) => id).join()} sources={shown} />}
            {constructing && feed && (
                <ConstructFeed
                    feed={feed}
                    sources={sources ?? []}
                    onRenamed={setFeed}
                    onAdded={(source) => setSources((current) => [...(current ?? []).filter(({ id }) => id !== source.id), source])}
                    onRemoved={(source) => setSources((current) => (current ?? []).filter(({ id }) => id !== source.id))}
                    reload={load}
                    onClose={() => setConstructing(false)}
                />
            )}
        </div>
    );
}
