"use client";

import { useEffect, useState } from "react";
import { useTranslations } from "@/contexts/LocaleContext";
import { postDiscoverTelegramLink } from "@/lib/api/generated/client";
import { DiscoverTelegramLink } from "@/lib/api/generated/model";
import type { ProviderFormProps } from ".";

/** How often to look whether the group was connected. That happens in Telegram. */
const CHECK_MS = 3000;

/** Adds one group by adding the bot to it. */
export default function TelegramGroup({ sources, reload, onDone }: ProviderFormProps) {
    const { t } = useTranslations();
    const [link, setLink] = useState<DiscoverTelegramLink | null>(null);
    const [error, setError] = useState<string | null>(null);
    const [known] = useState(() => new Set(sources.map(({ id }) => id)));
    const connected = sources.some(({ id, provider }) => provider === "telegram_group" && !known.has(id));

    useEffect(() => {
        postDiscoverTelegramLink().then(setLink, (cause) => setError(cause instanceof Error ? cause.message : String(cause)));
    }, []);

    useEffect(() => {
        if (!link) return;
        const timer = setInterval(() => void reload(), CHECK_MS);
        return () => clearInterval(timer);
    }, [link, reload]);

    useEffect(() => {
        if (connected) onDone();
    }, [connected, onDone]);

    if (error) return <p role="alert" className="text-red-500 text-sm">{error}</p>;
    if (!link) return <p role="status" className="text-muted-foreground text-sm">{t("common.loading")}</p>;
    return (
        <div className="space-y-3 text-sm">
            <p>{t("discover.groupHelp")}</p>
            {link.needs_admin && <p>{t("discover.groupAdmin")}</p>}
            <a href={link.url} target="_blank" rel="noreferrer" className="inline-block bg-primary-0 px-3 py-2 rounded-lg font-medium text-primary-foreground">{t("discover.chooseGroup")}</a>
            <p role="status" className="text-muted-foreground">{t("discover.telegram_group.waiting")}</p>
        </div>
    );
}
