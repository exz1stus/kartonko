"use client";

import { useEffect, useState } from "react";
import { Check, Plus } from "lucide-react";
import { useTranslations } from "@/contexts/LocaleContext";
import { listDiscoverTelegramChats, postDiscoverSource } from "@/lib/api/generated/client";
import { DiscoverTelegramChat, ListDiscoverTelegramChatsProvider } from "@/lib/api/generated/model";
import type { ProviderFormProps } from ".";

/** Adds chats of the connected Telegram account. */
export default function TelegramChats({ kind, sources, onAdded }: ProviderFormProps) {
    const { t } = useTranslations();
    const [chats, setChats] = useState<DiscoverTelegramChat[] | null>(null);
    const [search, setSearch] = useState("");
    const [adding, setAdding] = useState<string | null>(null);
    const [error, setError] = useState<string | null>(null);
    const added = new Set(sources.map(({ ref }) => ref));
    const shown = chats?.filter(({ title }) => title.toLowerCase().includes(search.trim().toLowerCase()));

    useEffect(() => {
        listDiscoverTelegramChats({ provider: kind as ListDiscoverTelegramChatsProvider })
            .then(setChats, (cause) => setError(cause instanceof Error ? cause.message : String(cause)));
    }, [kind]);

    const add = async (ref: string) => {
        setAdding(ref);
        setError(null);
        try {
            onAdded(await postDiscoverSource({ provider: kind, ref }));
        } catch (cause) {
            setError(cause instanceof Error ? cause.message : String(cause));
        }
        setAdding(null);
    };

    return (
        <div className="space-y-3 text-sm">
            {error && <p role="alert" className="text-red-500">{error}</p>}
            {!chats && !error && <p role="status" className="text-muted-foreground">{t("common.loading")}</p>}
            {chats && <input autoFocus type="search" value={search} onChange={(event) => setSearch(event.target.value)} aria-label={t("discover.searchChats")} placeholder={t("discover.searchChats")} autoComplete="off" className="px-3 py-2 w-full control-shell" />}
            {shown?.length === 0 && <p>{t("discover.noChats")}</p>}
            <ul className="space-y-1 max-h-[50vh] overflow-y-auto">
                {shown?.map(({ ref, title }) => (
                    <li key={ref}>
                        <button type="button" disabled={adding !== null || added.has(ref)} onClick={() => void add(ref)} className="flex items-center gap-3 enabled:hover:bg-surface-20 disabled:opacity-50 px-3 py-2 border border-surface-20 rounded-xl w-full text-left enabled:cursor-pointer">
                            <span className="truncate">{title}</span>
                            {added.has(ref) ? <Check size={16} aria-label={t("discover.inFeed")} className="ml-auto shrink-0" /> : <Plus size={16} className="ml-auto shrink-0" />}
                        </button>
                    </li>
                ))}
            </ul>
        </div>
    );
}
