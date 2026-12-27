"use client";

import { useState } from "react";
import { Check, ListChecks, X } from "lucide-react";
import { toast } from "sonner";
import BoardSearchList from "@/components/Boards/BoardSearchList";
import TagSelector from "@/components/Tags/TagSelector";
import { useTranslations } from "@/contexts/LocaleContext";
import { useGallerySelection } from "@/hooks/useGallerySelection";
import useSaveDiscoverItems from "@/hooks/useSaveDiscoverItems";
import { postTagsBatch } from "@/lib/api/generated/client";
import { BoardResponse } from "@/lib/api/generated/model";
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
    const save = useSaveDiscoverItems(getSrc, onSaved);
    const [tags, setTags] = useState<string[]>([]);
    const [newTags, setNewTags] = useState<string[]>([]);
    const [board, setBoard] = useState<BoardResponse | null>(null);
    const [progress, setProgress] = useState<number | null>(null);
    const saving = progress !== null;

    const saveAll = async () => {
        if (saving) return;
        setProgress(0);
        try {
            if (newTags.length > 0) await postTagsBatch({ names: newTags });
            const { imageIds, failed } = await save(items, { tags: [...tags, ...newTags], onProgress: setProgress });
            if (board && imageIds.length > 0) {
                const result = await addImagesToBoard(board.id, imageIds);
                if (result.failed) toast.error(t("boards.addFailed", { count: result.failed, name: board.name }));
                else toast.success(t("boards.added", { count: result.added.length, name: board.name }));
            }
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
