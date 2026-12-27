"use client";

import { FormEvent, useState } from "react";
import { useRouter } from "next/navigation";
import { Trash2 } from "lucide-react";
import Modal from "@/components/Modal";
import VisibilitySelect from "@/components/VisibilitySelect";
import { ImageSearch } from "@/components/Gallery/ImageSearch";
import { dangerButton, primaryButton } from "@/components/controls";
import { useDialog } from "@/contexts/AlertDialogContext";
import { useTranslations } from "@/contexts/LocaleContext";
import { deleteBoard, patchBoard } from "@/lib/api/generated/client";
import { BoardResponse } from "@/lib/api/generated/model";
import { boardSearchOf, isQueryEmpty, SearchQuery } from "@/lib/query";

interface Props {
    board: BoardResponse;
    onSaved: (board: BoardResponse) => void;
    onClose: () => void;
}

export default function BoardSettings({ board, onSaved, onClose }: Props) {
    const { t } = useTranslations();
    const router = useRouter();
    const confirm = useDialog();
    const [visibility, setVisibility] = useState(board.visibility);
    const [search, setSearch] = useState<SearchQuery>(board.search ?? {});
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState<string | null>(null);

    const attempt = async (action: () => Promise<void>, fallback: string) => {
        setBusy(true);
        setError(null);
        try {
            await action();
        } catch (cause) {
            setError(cause instanceof Error ? cause.message : fallback);
            setBusy(false);
        }
    };

    const save = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        const data = new FormData(event.currentTarget);
        const name = String(data.get("name") ?? "").trim();
        if (!name) return;
        void attempt(async () => onSaved(await patchBoard(board.id, {
            name,
            description: String(data.get("description") ?? "").trim(),
            visibility,
            search: board.search && boardSearchOf(search),
        })), t("error.couldNotSaveBoard"));
    };

    const remove = async () => {
        if (!await confirm(t("boards.deleteConfirm", { name: board.name }), { title: t("boards.delete"), confirmText: t("boards.delete") })) return;
        void attempt(async () => {
            await deleteBoard(board.id);
            router.push("/boards");
            router.refresh();
        }, t("error.couldNotDeleteBoard"));
    };

    return (
        <Modal title={t("boards.edit")} onClose={onClose}>
            <form onSubmit={save} className="space-y-4">
                <label className="flex flex-col gap-2 text-sm">
                    <span className="font-medium">{t("boards.name")}</span>
                    <input name="name" required maxLength={120} defaultValue={board.name} autoComplete="off" className="px-3 py-2 w-full control-shell" />
                </label>
                <label className="flex flex-col gap-2 text-sm">
                    <span className="font-medium">{t("boards.descriptionField")}</span>
                    <textarea name="description" maxLength={500} rows={3} defaultValue={board.description} className="px-3 py-2 w-full control-shell" />
                </label>
                <VisibilitySelect board value={visibility} onChange={setVisibility} />
                {board.search && (
                    <div className="space-y-2 text-sm">
                        <p className="font-medium">{t("boards.smartSearch")}</p>
                        <ImageSearch initialQuery={search} onQueryChange={setSearch} />
                    </div>
                )}
                {error && <p role="alert" className="text-red-500 text-sm">{error}</p>}
                <div className="flex flex-wrap justify-between gap-2">
                    <button disabled={busy || (!!board.search && isQueryEmpty(search))} className={primaryButton}>{t("common.save")}</button>
                    <button type="button" disabled={busy} onClick={() => void remove()} className={dangerButton}><Trash2 size={16} />{t("boards.delete")}</button>
                </div>
            </form>
        </Modal>
    );
}
