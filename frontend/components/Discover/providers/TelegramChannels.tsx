"use client";

import { FormEvent, useState } from "react";
import { Plus } from "lucide-react";
import { useTranslations } from "@/contexts/LocaleContext";
import { postDiscoverSource } from "@/lib/api/generated/client";
import type { ProviderFormProps } from ".";

/** Adds one or more public channels. */
export default function TelegramChannels({ onAdded, onDone }: ProviderFormProps) {
    const { t } = useTranslations();
    const [input, setInput] = useState("");
    const [adding, setAdding] = useState(false);
    const [errors, setErrors] = useState<string[]>([]);
    const refs = [...new Set(input.split(/[\s,]+/).filter(Boolean))];

    const add = async (event: FormEvent) => {
        event.preventDefault();
        if (adding || refs.length === 0) return;
        setAdding(true);
        setErrors([]);
        const failed: { ref: string; error: string }[] = [];
        for (const ref of refs) {
            try {
                onAdded(await postDiscoverSource({ provider: "telegram_channel", ref }));
            } catch (cause) {
                failed.push({ ref, error: cause instanceof Error ? cause.message : String(cause) });
            }
        }
        setAdding(false);
        if (failed.length === 0) return onDone();
        // Leave only those to correct.
        setInput(failed.map(({ ref }) => ref).join("\n"));
        setErrors(failed.map(({ ref, error }) => `${ref}: ${error}`));
    };

    return (
        <form onSubmit={(event) => void add(event)} className="space-y-3">
            <label className="block space-y-1 text-sm">
                <span>{t("discover.telegram_channel.label")}</span>
                <textarea
                    autoFocus
                    rows={4}
                    value={input}
                    onChange={(event) => setInput(event.target.value)}
                    placeholder={"@wallpapers\nhttps://t.me/telegram"}
                    autoComplete="off"
                    spellCheck={false}
                    className="px-3 py-2 w-full resize-y control-shell"
                />
            </label>
            {errors.length > 0 && <ul role="alert" className="text-red-500 text-sm break-words">{errors.map((error) => <li key={error}>{error}</li>)}</ul>}
            <button disabled={adding || refs.length === 0} className="inline-flex items-center gap-1 bg-primary-0 disabled:opacity-50 px-3 py-2 rounded-lg font-medium text-primary-foreground text-sm cursor-pointer">
                <Plus size={16} />{adding ? t("common.loading") : t("discover.telegram_channel.add")}
            </button>
        </form>
    );
}
