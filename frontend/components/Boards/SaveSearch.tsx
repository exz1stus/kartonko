"use client";

import { FormEvent, useState } from "react";
import { useRouter } from "next/navigation";
import { FolderSearch, X } from "lucide-react";
import { Dialog } from "radix-ui";
import { Button } from "@/components/ui/button";
import VisibilitySelect from "@/components/VisibilitySelect";
import { useAuth } from "@/contexts/AuthContext";
import { useTranslations } from "@/contexts/LocaleContext";
import { postBoard } from "@/lib/api/generated/client";
import type { AccessVisibility } from "@/lib/api/generated/model";
import { boardSearchOf, isQueryEmpty, SearchQuery } from "@/lib/query";

/** Makes a smart board from a search. */
export default function SaveSearch({ query }: { query: SearchQuery }) {
    const { t } = useTranslations();
    const { user } = useAuth();
    const router = useRouter();
    const [open, setOpen] = useState(false);
    const [name, setName] = useState("");
    const [visibility, setVisibility] = useState<AccessVisibility | null>(null);
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState<string | null>(null);
    // A board cannot keep the image that a search compares with.
    if (!user || query.similar || isQueryEmpty(query)) return null;

    const save = async (event: FormEvent) => {
        event.preventDefault();
        if (saving || !name.trim()) return;
        setSaving(true);
        setError(null);
        try {
            const board = await postBoard({ name: name.trim(), description: "", search: boardSearchOf(query), visibility: visibility ?? undefined });
            router.push(`/board/${encodeURIComponent(board.slug)}`);
        } catch (cause) {
            setError(cause instanceof Error ? cause.message : t("error.couldNotCreateBoard"));
            setSaving(false);
        }
    };

    return (
        <Dialog.Root open={open} onOpenChange={setOpen}>
            <Dialog.Trigger asChild>
                <Button variant="ghost" size="icon" className="mr-2 shrink-0" aria-label={t("boards.saveSearch")} title={t("boards.saveSearch")}><FolderSearch /></Button>
            </Dialog.Trigger>
            <Dialog.Portal>
                <Dialog.Overlay className="z-50 fixed inset-0 bg-black/55" />
                <Dialog.Content className="top-1/2 left-1/2 z-50 fixed bg-background shadow-2xl p-5 border rounded-xl w-[min(28rem,calc(100vw-2rem))] text-foreground -translate-x-1/2 -translate-y-1/2">
                    <div className="flex justify-between items-center mb-1">
                        <Dialog.Title className="font-semibold text-lg">{t("boards.saveSearch")}</Dialog.Title>
                        <Dialog.Close asChild><Button variant="ghost" size="icon-sm" aria-label={t("common.cancel")}><X /></Button></Dialog.Close>
                    </div>
                    <Dialog.Description className="mb-4 text-muted-foreground text-sm">{t("boards.smartHelp")}</Dialog.Description>
                    <form onSubmit={(event) => void save(event)} className="space-y-4">
                        <label className="flex flex-col gap-1 text-sm">
                            <span className="font-medium">{t("boards.name")}</span>
                            <input autoFocus required maxLength={120} value={name} onChange={(event) => setName(event.target.value)} autoComplete="off" className="px-3 py-2 control-shell" />
                        </label>
                        <VisibilitySelect board value={visibility ?? user.default_visibility} onChange={setVisibility} />
                        {error && <p role="alert" className="text-red-500 text-sm">{error}</p>}
                        <Button disabled={saving || !name.trim()} className="w-full">{saving ? t("boards.creating") : t("boards.create")}</Button>
                    </form>
                </Dialog.Content>
            </Dialog.Portal>
        </Dialog.Root>
    );
}
