"use client";

import { FormEvent, useState } from "react";
import { Plus } from "lucide-react";
import { MessageKey, useTranslations } from "@/contexts/LocaleContext";
import { postDiscoverSource } from "@/lib/api/generated/client";
import { primaryButton } from "@/components/controls";
import { ProviderFormProps } from "./types";

interface Props extends ProviderFormProps {
    label: MessageKey;
    submit: MessageKey;
    placeholder: string;
}

/** Adds one or more sources by typing them. */
export default function RefsForm({ kind, sources, onAdded, onDone, label, submit, placeholder }: Props) {
    const { t } = useTranslations();
    const [input, setInput] = useState("");
    const [adding, setAdding] = useState(false);
    const [errors, setErrors] = useState<string[]>([]);
    /** Names of sources that were in the feed before, maybe through another provider. */
    const [existing, setExisting] = useState<string[]>([]);
    const refs = [...new Set(input.split(/[\s,]+/).filter(Boolean))];

    const add = async (event: FormEvent) => {
        event.preventDefault();
        if (adding || refs.length === 0) return;
        setAdding(true);
        setErrors([]);
        setExisting([]);
        const known: string[] = [];
        const failed: { ref: string; error: string }[] = [];
        for (const ref of refs) {
            try {
                const source = await postDiscoverSource({ provider: kind, ref });
                if (sources.some(({ id }) => id === source.id)) known.push(source.title);
                onAdded(source);
            } catch (cause) {
                failed.push({ ref, error: cause instanceof Error ? cause.message : String(cause) });
            }
        }
        setAdding(false);
        if (failed.length === 0 && known.length === 0) return onDone();
        // Leave only those to correct.
        setInput(failed.map(({ ref }) => ref).join("\n"));
        setExisting([...new Set(known)]);
        setErrors(failed.map(({ ref, error }) => `${ref}: ${error}`));
    };

    return (
        <form onSubmit={(event) => void add(event)} className="space-y-4">
            <label className="flex flex-col gap-2 text-sm">
                <span>{t(label)}</span>
                <textarea
                    autoFocus
                    rows={4}
                    value={input}
                    onChange={(event) => setInput(event.target.value)}
                    placeholder={placeholder}
                    autoComplete="off"
                    spellCheck={false}
                    className="px-3 py-2 w-full resize-y control-shell"
                />
            </label>
            {existing.length > 0 && <p role="status" className="text-muted-foreground text-sm">{t("discover.alreadyInFeed", { names: existing.join(", ") })}</p>}
            {errors.length > 0 && <ul role="alert" className="text-red-500 text-sm break-words">{errors.map((error) => <li key={error}>{error}</li>)}</ul>}
            <button disabled={adding || refs.length === 0} className={primaryButton}>
                <Plus size={16} />{adding ? t("common.loading") : t(submit)}
            </button>
        </form>
    );
}
