"use client";

import { FormEvent, useCallback, useState } from "react";
import Link from "next/link";
import { Pencil, Search, Trash2 } from "lucide-react";
import { useDebounce } from "use-debounce";
import Modal from "@/components/Modal";
import NameField from "@/components/NameField";
import { iconButton, list, primaryButton, row, secondaryButton } from "@/components/controls";
import { useDialog } from "@/contexts/AlertDialogContext";
import { useAuth } from "@/contexts/AuthContext";
import { useTranslations } from "@/contexts/LocaleContext";
import usePagedResults from "@/hooks/usePagedResults";
import { deleteTag, getTags, patchTag, postTag } from "@/lib/api/generated/client";
import { tagPath } from "@/lib/image/imagePath";
import { sanitizeName } from "@/lib/sanitizeName";

interface Props {
    /** The new name, or null if it was deleted. The old name is null for a new tag. */
    onChanged: (from: string | null, to: string | null) => void;
    onClose: () => void;
}

const nameIn = (form: HTMLFormElement) => sanitizeName(String(new FormData(form).get("name") ?? "").trim());

/** Finds, creates, renames and deletes tags. */
export default function ManageTags({ onChanged, onClose }: Props) {
    const { user } = useAuth();
    const { t } = useTranslations();
    const confirm = useDialog();
    const [search, setSearch] = useState("");
    const [prefix] = useDebounce(search.trim(), 250);
    const [editing, setEditing] = useState<number | null>(null);
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const fetchPage = useCallback((query: string, cursor: number, limit: number) => getTags({ prefix: query, cursor, limit }), []);
    const tags = usePagedResults(prefix, fetchPage, 40);

    const attempt = async (action: () => Promise<unknown>, from: string | null, to: string | null) => {
        if (busy) return;
        setBusy(true);
        setError(null);
        try {
            await action();
            setEditing(null);
            tags.refresh();
            onChanged(from, to);
        } catch (cause) {
            setError(cause instanceof Error ? cause.message : String(cause));
        } finally {
            setBusy(false);
        }
    };

    const create = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        const form = event.currentTarget;
        const name = nameIn(form);
        if (!name) return setError(t("tags.invalid"));
        void attempt(async () => {
            await postTag({ name });
            form.reset();
        }, null, name);
    };

    const rename = (event: FormEvent<HTMLFormElement>, id: number, from: string) => {
        event.preventDefault();
        const name = nameIn(event.currentTarget);
        if (!name) return setError(t("tags.invalid"));
        void attempt(() => patchTag(id, { name }), from, name);
    };

    const remove = async (id: number, name: string) => {
        if (!await confirm(t("tags.deleteConfirm", { name }), { title: t("common.delete"), confirmText: t("common.delete") })) return;
        void attempt(() => deleteTag(id), name, null);
    };

    return (
        <Modal title={t(user ? "tags.manage" : "nav.tags")} onClose={onClose}>
            <div className="space-y-4">
                {user && (
                    <form onSubmit={create} className="flex items-end gap-2">
                        <label className="flex flex-col flex-1 gap-2 min-w-0 text-sm">
                            <span className="font-medium">{t("tags.new")}</span>
                            <NameField name="name" required maxLength={120} placeholder={t("tags.enterName")} className="px-3 py-2 w-full control-shell" />
                        </label>
                        <button disabled={busy} className={`mb-0.5 ${primaryButton}`}>{t("tags.create")}</button>
                    </form>
                )}
                <label className="flex items-center gap-2 px-3 control-shell">
                    <Search size={16} aria-hidden="true" />
                    <input type="search" value={search} onChange={(event) => setSearch(event.target.value)} placeholder={t("tags.search")} aria-label={t("tags.search")} className="py-2 outline-none w-full min-w-0" />
                </label>
                {error && <p role="alert" className="text-red-500 text-sm">{error}</p>}
                {tags.items.length > 0 && (
                    <ul className={list}>
                        {tags.items.map((tag) => (
                            <li key={tag.id} className={row}>
                                {editing === tag.id ? (
                                    <form onSubmit={(event) => rename(event, tag.id, tag.name)} className="flex flex-1 gap-2 min-w-0">
                                        <NameField name="name" defaultValue={tag.name} required autoFocus className="flex-1 px-3 min-w-0 control-shell" />
                                        <button disabled={busy} className={primaryButton}>{t("common.save")}</button>
                                        <button type="button" onClick={() => setEditing(null)} className={secondaryButton}>{t("common.cancel")}</button>
                                    </form>
                                ) : <>
                                    <Link href={tagPath(tag.name)} onClick={onClose} className="flex-1 min-w-0 hover:underline truncate">{tag.name}</Link>
                                    <span className="text-muted-foreground text-sm tabular-nums shrink-0">{t("tags.count", { count: tag.image_count })}</span>
                                    {!!user && (user.id === tag.user_id || user.privilege === "Moderator") && (
                                        <div className="flex shrink-0">
                                            <button type="button" onClick={() => setEditing(tag.id)} aria-label={t("tags.rename", { name: tag.name })} title={t("tags.rename", { name: tag.name })} className={iconButton}><Pencil size={16} /></button>
                                            <button type="button" disabled={busy} onClick={() => void remove(tag.id, tag.name)} aria-label={`${t("common.delete")} ${tag.name}`} title={t("common.delete")} className={iconButton}><Trash2 size={16} /></button>
                                        </div>
                                    )}
                                </>}
                            </li>
                        ))}
                    </ul>
                )}
                <div role="status" className="text-muted-foreground text-sm text-center">
                    {tags.loading ? t("tags.loading")
                        : tags.error ? <span className="text-red-500">{tags.error} <button type="button" onClick={tags.retry} className="underline">{t("common.retry")}</button></span>
                        : tags.items.length === 0 ? t(prefix ? "tags.noResults" : "tags.empty")
                        : tags.hasMore && <button type="button" onClick={tags.loadMore} className={secondaryButton}>{t("tags.loadMore")}</button>}
                </div>
            </div>
        </Modal>
    );
}
