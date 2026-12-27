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
import { primaryButton, secondaryButton } from "./styles";

const ACTIVE_KEY = "discover:active";

const chip = (active: boolean) =>
    `inline-flex h-9 shrink-0 items-center gap-2 rounded-lg border px-3 text-sm transition-colors cursor-pointer focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring ${active ? "gallery-selection-toggle-selected" : "border-transparent hover:bg-surface-20"}`;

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
    // What was added in two ways is only shown once.
    const distinct = sources?.filter((source) => !source.duplicate_of) ?? [];
    const active = distinct.find((source) => source.id === activeId);
    const shown = active ? [active] : distinct;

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
        <button type="button" aria-label={t("discover.construct")} title={t("discover.construct")} onClick={() => setConstructing(true)} className={sources?.length ? secondaryButton : primaryButton}>
            <SlidersHorizontal size={16} /><span className={sources?.length ? "hidden sm:inline" : ""}>{t("discover.construct")}</span>
        </button>
    );

    return (
        <div className="flex flex-col h-full">
            {feed && !!sources?.length && (
                <div className="flex items-center gap-2 px-4 border-surface-20 border-b h-14 shrink-0">
                    <button type="button" aria-pressed={!active} title={feed.name || undefined} onClick={() => show(null)} className={chip(!active)}>
                        <span className="max-w-32 sm:max-w-48 font-medium truncate">{feed.name || t("discover.defaultName")}</span>
                    </button>
                    <div
                        role="group"
                        aria-label={t("discover.sources")}
                        // Lets a normal mouse wheel scroll it sideways.
                        onWheel={(event) => { if (!event.deltaX) event.currentTarget.scrollLeft += event.deltaY; }}
                        className="flex flex-1 items-center gap-1 px-2 border-surface-20 border-l min-w-0 h-9 overflow-x-auto [scrollbar-width:thin]"
                    >
                        {distinct.map((source) => (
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
                <div className="flex flex-col flex-1 justify-center items-center gap-4 p-6 text-center">
                    <div className="space-y-2 max-w-sm">
                        <h1 className="font-medium text-xl">{t("discover.emptyTitle")}</h1>
                        <p className="text-muted-foreground text-sm">{t("discover.empty")}</p>
                    </div>
                    {constructButton}
                </div>
            )}
            {shown.length > 0 && <DiscoverFeed key={shown.map(({ id }) => id).join()} sources={shown} />}
            {constructing && feed && (
                <ConstructFeed
                    feed={feed}
                    sources={sources ?? []}
                    onRenamed={setFeed}
                    onAdded={(source) => setSources((current) => current?.some(({ id }) => id === source.id) ? current : [...(current ?? []), source])}
                    reload={load}
                    onClose={() => setConstructing(false)}
                />
            )}
        </div>
    );
}
