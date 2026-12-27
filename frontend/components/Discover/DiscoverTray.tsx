"use client";

import { useState } from "react";
import { Check, ListChecks, X } from "lucide-react";
import { toast } from "sonner";
import BoardSearchList from "@/components/Boards/BoardSearchList";
import TagSelector from "@/components/Tags/TagSelector";
import { useTranslations } from "@/contexts/LocaleContext";
import useDuplicateDialog from "@/hooks/useDuplicateDialog";
import { useGallerySelection } from "@/hooks/useGallerySelection";
import ApiError from "@/lib/api/error";
import { postTagsBatch, saveDiscoverItem } from "@/lib/api/generated/client";
import { BoardResponse, ImageDuplicate, ImageDuplicateError } from "@/lib/api/generated/model";
import { FeedItem } from "@/lib/discover/feed";
import { DISCOVER_SCOPE, selectionId } from "@/lib/discover/selection";
import { addImagesToBoard } from "@/lib/image/addImagesToBoard";
import { iconButton, primaryButton } from "./styles";

interface Props {
    items: FeedItem[];
    getSrc: (entry: FeedItem) => string;
    onSaved: (entry: FeedItem, imageId: number) => void;
}

/** Saves the selected items, with common tags and optionally to a board. */
export default function DiscoverTray({ items, getSrc, onSaved }: Props) {
    const { t } = useTranslations();
    const clear = useGallerySelection(DISCOVER_SCOPE, (state) => state.clear);
    const selectMany = useGallerySelection(DISCOVER_SCOPE, (state) => state.selectMany);
    const confirmDifferent = useDuplicateDialog();
    const [tags, setTags] = useState<string[]>([]);
    const [newTags, setNewTags] = useState<string[]>([]);
    const [board, setBoard] = useState<BoardResponse | null>(null);
    const [progress, setProgress] = useState<number | null>(null);
    const saving = progress !== null;

    const saveAll = async () => {
        if (saving) return;
        setProgress(0);
        const imageIds: number[] = [];
        const similar: { entry: FeedItem; duplicates: ImageDuplicate[] }[] = [];
        const failed: FeedItem[] = [];
        let existing = 0;
        let lastError = "";

        const save = async (entry: FeedItem, notDuplicateOf?: number[]) => {
            try {
                const result = await saveDiscoverItem(entry.sourceId, entry.item.id, { tags: [...tags, ...newTags], not_duplicate_of: notDuplicateOf });
                imageIds.push(result.image.id);
                if (result.existing) existing++;
                onSaved(entry, result.image.id);
            } catch (error) {
                const duplicates = error instanceof ApiError && error.status === 409 ? (error.data as ImageDuplicateError).duplicates : undefined;
                if (duplicates?.length && !notDuplicateOf) {
                    similar.push({ entry, duplicates });
                    return;
                }
                failed.push(entry);
                lastError = error instanceof Error ? error.message : String(error);
            }
        };

        try {
            if (newTags.length > 0) await postTagsBatch({ names: newTags });
            for (const [index, entry] of items.entries()) {
                await save(entry);
                setProgress(index + 1);
            }
            // Questions come last, so that nothing waits for an answer.
            for (const { entry, duplicates } of similar) {
                if (await confirmDifferent(getSrc(entry), duplicates)) await save(entry, duplicates.map(({ image }) => image.id));
            }
            if (board && imageIds.length > 0) {
                const result = await addImagesToBoard(board.id, imageIds);
                if (result.failed) toast.error(t("boards.addFailed", { count: result.failed, name: board.name }));
                else toast.success(t("boards.added", { count: result.added.length, name: board.name }));
            }
            if (imageIds.length > existing) toast.success(t("discover.saved", { count: imageIds.length - existing }));
            if (existing > 0) toast.message(t("discover.existing", { count: existing }));
            if (failed.length > 0) toast.error(t("discover.failed", { count: failed.length, error: lastError }));
            if (failed.length > 0) selectMany(failed.map(({ sourceId, item }) => selectionId(sourceId, item.id)));
            else clear();
            // The new tags exist now.
            setTags((current) => [...new Set([...current, ...newTags])]);
            setNewTags([]);
        } catch (error) {
            toast.error(error instanceof Error ? error.message : String(error));
        } finally {
            setProgress(null);
        }
    };

    return (
        <aside aria-label={t("gallery.selectedActions")} className="right-4 bottom-4 z-50 fixed flex flex-col gap-3 bg-surface-0 shadow-xl p-4 border border-surface-30 rounded-2xl w-[min(22rem,calc(100vw-2rem))] interface-chrome">
            <div className="flex items-center gap-2">
                <ListChecks size={18} />
                <strong className="flex-1 font-medium tabular-nums">{t("gallery.selected", { count: items.length })}</strong>
                <button type="button" disabled={saving} onClick={clear} aria-label={t("gallery.clearSelection")} title={t("gallery.clearSelection")} className={`-my-1 -mr-1 ${iconButton}`}><X size={18} /></button>
            </div>
            <TagSelector
                tags={tags}
                onTagsUpdate={setTags}
                removeTag={(tag) => setTags((current) => current.filter((name) => name !== tag))}
                newTags={newTags}
                onNewTagsUpdate={setNewTags}
                removeNewTag={(tag) => setNewTags((current) => current.filter((name) => name !== tag))}
            />
            <details>
                <summary className="px-1 text-sm cursor-pointer">{board ? board.name : t("discover.toBoard")}</summary>
                <div className="flex flex-col pt-2 h-56">
                    <BoardSearchList renderBoard={(item) => (
                        <button type="button" aria-pressed={board?.id === item.id} onClick={() => setBoard(board?.id === item.id ? null : item)} className="flex justify-between items-center hover:bg-surface-20 px-3 py-2 rounded-lg w-full text-left">
                            <span className="truncate">{item.name}</span>{board?.id === item.id && <Check size={16} />}
                        </button>
                    )} />
                </div>
            </details>
            <button type="button" disabled={saving} onClick={() => void saveAll()} className={`tabular-nums ${primaryButton}`}>
                {saving ? t("discover.saving", { done: progress, total: items.length }) : t("discover.save", { count: items.length })}
            </button>
        </aside>
    );
}
