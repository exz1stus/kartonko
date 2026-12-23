"use client";

import { FormEvent, useEffect, useState } from "react";
import { Plus, Users, X } from "lucide-react";
import { toast } from "sonner";
import { useTranslations } from "@/contexts/LocaleContext";
import { deleteDiscoverSource, listDiscoverSources, postDiscoverSource, postDiscoverTelegramLink } from "@/lib/api/generated/client";
import { DiscoverSource, DiscoverTelegramLink } from "@/lib/api/generated/model";
import DiscoverFeed from "./DiscoverFeed";
import SourceIcon from "./SourceIcon";

const message = (error: unknown) => error instanceof Error ? error.message : String(error);

const chip = (active: boolean) =>
    `inline-flex h-10 items-center gap-1 rounded-xl border px-3 text-sm transition cursor-pointer ${active ? "gallery-selection-toggle-selected" : "border-surface-30 hover:bg-surface-20"}`;

/** Images of the sources that the user follows. */
export default function Discover() {
    const { t } = useTranslations();
    const [sources, setSources] = useState<DiscoverSource[] | null>(null);
    const [error, setError] = useState<string | null>(null);
    /** Null shows all sources. */
    const [activeId, setActiveId] = useState<number | null>(null);
    const [input, setInput] = useState("");
    const [adding, setAdding] = useState(false);
    const [groupLink, setGroupLink] = useState<DiscoverTelegramLink | null>(null);
    const active = sources?.find((source) => source.id === activeId);
    const shown = active ? [active] : sources ?? [];

    useEffect(() => {
        const load = () => listDiscoverSources().then((loaded) => {
            setSources(loaded);
            setError(null);
        }, (cause) => setError(message(cause)));
        void load();
        // Groups are connected in Telegram, so look again when the user comes back.
        const onVisibility = () => {
            if (!document.hidden) void load();
        };
        document.addEventListener("visibilitychange", onVisibility);
        return () => document.removeEventListener("visibilitychange", onVisibility);
    }, []);

    const connectGroup = async () => {
        if (groupLink) {
            setGroupLink(null);
            return;
        }
        try {
            setGroupLink(await postDiscoverTelegramLink());
        } catch (cause) {
            toast.error(message(cause));
        }
    };

    const add = async (event: FormEvent) => {
        event.preventDefault();
        if (!input.trim() || adding) return;
        setAdding(true);
        try {
            const source = await postDiscoverSource({ provider: "telegram_channel", ref: input });
            setSources((current) => [...(current ?? []).filter(({ id }) => id !== source.id), source]);
            setActiveId(source.id);
            setInput("");
        } catch (cause) {
            toast.error(message(cause));
        } finally {
            setAdding(false);
        }
    };

    const remove = async (source: DiscoverSource) => {
        try {
            await deleteDiscoverSource(source.id);
            setSources((current) => (current ?? []).filter(({ id }) => id !== source.id));
        } catch (cause) {
            toast.error(message(cause));
        }
    };

    return (
        <div className="flex flex-col h-full">
            <div className="flex flex-wrap items-center gap-2 p-4 border-surface-20 border-b shrink-0">
                <div role="group" aria-label={t("discover.sources")} className="flex flex-wrap gap-2">
                    {!!sources?.length && (
                        <button type="button" aria-pressed={!active} onClick={() => setActiveId(null)} className={chip(!active)}>
                            {t("discover.all")}
                        </button>
                    )}
                    {sources?.map((source) => (
                        <span
                            key={source.id}
                            className={chip(source === active)}
                        >
                            <button type="button" aria-pressed={source === active} title={source.ref} onClick={() => setActiveId(source.id)} className="inline-flex items-center gap-2 max-w-48 cursor-pointer">
                                <SourceIcon source={source} />
                                <span className="truncate">{source.title}</span>
                            </button>
                            <button type="button" aria-label={t("discover.remove", { name: source.title })} title={t("discover.remove", { name: source.title })} onClick={() => void remove(source)} className="opacity-60 hover:opacity-100 cursor-pointer">
                                <X size={14} />
                            </button>
                        </span>
                    ))}
                </div>
                <form onSubmit={(event) => void add(event)} className="flex gap-2">
                    <input
                        value={input}
                        onChange={(event) => setInput(event.target.value)}
                        placeholder={t("discover.addPlaceholder")}
                        aria-label={t("discover.addLabel")}
                        autoComplete="off"
                        spellCheck={false}
                        className="px-3 py-2 w-56 text-sm control-shell"
                    />
                    <button disabled={adding || !input.trim()} className="inline-flex items-center gap-1 hover:bg-surface-20 disabled:opacity-50 px-3 py-2 border border-surface-30 rounded-xl text-sm">
                        <Plus size={16} />{t("discover.add")}
                    </button>
                </form>
                <button type="button" aria-expanded={groupLink !== null} onClick={() => void connectGroup()} className="inline-flex items-center gap-1 hover:bg-surface-20 px-3 py-2 border border-surface-30 rounded-xl text-sm cursor-pointer">
                    <Users size={16} />{t("discover.connectGroup")}
                </button>
                {groupLink && (
                    <div className="space-y-2 bg-surface-10 p-3 border border-surface-20 rounded-xl w-full text-sm">
                        <p>{t("discover.groupHelp")}</p>
                        {groupLink.needs_admin && <p>{t("discover.groupAdmin")}</p>}
                        <a href={groupLink.url} target="_blank" rel="noreferrer" className="inline-block bg-primary-0 px-3 py-2 rounded-lg font-medium text-primary-foreground">{t("discover.chooseGroup")}</a>
                    </div>
                )}
            </div>
            {error && <p role="alert" className="p-6 text-red-500 text-center">{error}</p>}
            {!error && sources === null && <p role="status" className="p-6 text-muted-foreground text-center">{t("common.loading")}</p>}
            {sources?.length === 0 && <p className="p-6 text-muted-foreground text-center">{t("discover.empty")}</p>}
            {shown.length > 0 && <DiscoverFeed key={shown.map(({ id }) => id).join()} sources={shown} />}
        </div>
    );
}
