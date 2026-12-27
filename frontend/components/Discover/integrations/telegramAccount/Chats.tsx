"use client";

import { useEffect, useState } from "react";
import { Check, Plus, Search } from "lucide-react";
import { useTranslations } from "@/contexts/LocaleContext";
import { listDiscoverTelegramChats, postDiscoverSource } from "@/lib/api/generated/client";
import { DiscoverTelegramChat, ListDiscoverTelegramChatsProvider } from "@/lib/api/generated/model";
import { list, rowButton } from "@/components/controls";
import { originOf } from "..";
import { ProviderFormProps } from "../types";

/** Adds chats of the connected Telegram account. */
export default function Chats({ kind, sources, onAdded }: ProviderFormProps) {
    const { t } = useTranslations();
    const [chats, setChats] = useState<DiscoverTelegramChat[] | null>(null);
    const [search, setSearch] = useState("");
    const [adding, setAdding] = useState<string | null>(null);
    const [error, setError] = useState<string | null>(null);
    const shown = chats?.filter(({ title }) => title.toLowerCase().includes(search.trim().toLowerCase()));

    useEffect(() => {
        listDiscoverTelegramChats({ provider: kind as ListDiscoverTelegramChatsProvider })
            .then(setChats, (cause) => setError(cause instanceof Error ? cause.message : String(cause)));
    }, [kind]);

    const add = async (ref: string) => {
        setAdding(ref);
        setError(null);
        try {
            const source = await postDiscoverSource({ provider: kind, ref });
            setChats((current) => current?.map((chat) => chat.ref === ref ? { ...chat, source_id: source.id } : chat) ?? null);
            onAdded(source);
        } catch (cause) {
            setError(cause instanceof Error ? cause.message : String(cause));
        }
        setAdding(null);
    };

    return (
        <div className="space-y-4 text-sm">
            {error && <p role="alert" className="text-red-500">{error}</p>}
            {!chats && !error && <p role="status" className="text-muted-foreground">{t("common.loading")}</p>}
            {chats && (
                <div className="flex items-center gap-2 px-3 control-shell">
                    <Search size={16} className="shrink-0" />
                    <input autoFocus type="search" value={search} onChange={(event) => setSearch(event.target.value)} aria-label={t("discover.searchChats")} placeholder={t("discover.searchChats")} autoComplete="off" className="py-2 w-full" />
                </div>
            )}
            {shown?.length === 0 && <p className="text-muted-foreground">{t("discover.noChats")}</p>}
            {!!shown?.length && <ul className={list}>
                {shown.map(({ ref, title, source_id }) => {
                    // The server knows it even if it was added in another way.
                    const source = sources.find(({ id }) => id === source_id);
                    const other = source && source.provider !== kind ? originOf(source) : undefined;
                    return (
                        <li key={ref}>
                            <button type="button" disabled={adding !== null || !!source} onClick={() => void add(ref)} className={`min-h-11 ${rowButton}`}>
                                <span className="flex-1 min-w-0 truncate">{title}</span>
                                {source && <span className="text-muted-foreground text-xs shrink-0">{other ? t("discover.addedFrom", { name: t(`discover.${other.integration.id}`) }) : t("discover.added")}</span>}
                                {source ? <Check size={16} className="shrink-0" /> : <Plus size={16} className="text-muted-foreground shrink-0" />}
                            </button>
                        </li>
                    );
                })}
            </ul>}
        </div>
    );
}
