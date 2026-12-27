"use client";

import { ReactNode, useState } from "react";
import { Check, ListChecks, X } from "lucide-react";
import { toast } from "sonner";
import BoardSearchList from "@/components/Boards/BoardSearchList";
import TagSelector from "@/components/Tags/TagSelector";
import { iconButton, primaryButton } from "@/components/controls";
import { useTranslations } from "@/contexts/LocaleContext";
import { useGallerySelection } from "@/hooks/useGallerySelection";
import { postTagsBatch } from "@/lib/api/generated/client";
import { addImagesToBoard } from "@/lib/image/addImagesToBoard";
import ImageDropTarget from "./ImageDropTarget";

interface Board {
    id: number;
    name: string;
}

interface Props {
    scope: string;
    count: number;
    canTag?: boolean;
    /** Whether saving does nothing without a tag or a board. */
    needsChoice?: boolean;
    disabled?: boolean;
    /** Gives the images the tags. Failed are the IDs in the selection. */
    save: (tags: string[], onProgress: (done: number) => void) => Promise<{ imageIds: number[]; failed: number[] }>;
    /** Lets images be dragged to a board in the list. */
    onDropOnBoard?: (board: Board, imageIds: number[]) => void;
    /** Images are dragged now, so the boards have to be in sight. */
    dragging?: boolean;
    /** More that can be done with the images. */
    children?: ReactNode;
}

/** Saves the selected images with common tags and to a board. */
export default function SelectionTray({ scope, count, canTag = true, needsChoice = false, disabled = false, save, onDropOnBoard, dragging = false, children }: Props) {
    const { t } = useTranslations();
    const clear = useGallerySelection(scope, (state) => state.clear);
    const selectMany = useGallerySelection(scope, (state) => state.selectMany);
    const targetBoard = useGallerySelection(scope, (state) => state.targetBoard);
    const [tags, setTags] = useState<string[]>([]);
    const [newTags, setNewTags] = useState<string[]>([]);
    /** Undefined until the user chooses. */
    const [chosen, setChosen] = useState<Board | null | undefined>();
    const board = chosen === undefined ? targetBoard : chosen;
    const [open, setOpen] = useState(false);
    const [progress, setProgress] = useState<number | null>(null);
    const saving = progress !== null;
    const allTags = canTag ? [...tags, ...newTags] : [];

    const saveAll = async () => {
        if (saving) return;
        setProgress(0);
        try {
            if (canTag && newTags.length > 0) await postTagsBatch({ names: newTags });
            const { imageIds, failed } = await save(allTags, setProgress);
            if (board && imageIds.length > 0) {
                const result = await addImagesToBoard(board.id, imageIds);
                if (result.failed) toast.error(t("boards.addFailed", { count: result.failed, name: board.name }));
                if (result.added.length) toast.success(t("boards.added", { count: result.added.length, name: board.name }));
                if (result.already) toast.message(t("boards.alreadyAdded", { count: result.already, name: board.name }));
            }
            if (failed.length > 0) selectMany(failed);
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
        <aside aria-label={t("gallery.selectedActions")} className="right-4 bottom-4 z-40 fixed flex flex-col gap-3 bg-surface-0 shadow-xl p-4 border border-surface-30 rounded-2xl w-[min(22rem,calc(100vw-2rem))] interface-chrome">
            <div className="flex items-center gap-2">
                <ListChecks size={18} />
                <strong className="flex-1 font-medium tabular-nums">{t("gallery.selected", { count })}</strong>
                <button type="button" disabled={saving || disabled} onClick={clear} aria-label={t("gallery.clearSelection")} title={t("gallery.clearSelection")} className={`-my-1 -mr-1 ${iconButton}`}><X size={18} /></button>
            </div>
            {canTag && !dragging && (
                <TagSelector
                    tags={tags}
                    onTagsUpdate={setTags}
                    removeTag={(tag) => setTags((current) => current.filter((name) => name !== tag))}
                    newTags={newTags}
                    onNewTagsUpdate={setNewTags}
                    removeNewTag={(tag) => setNewTags((current) => current.filter((name) => name !== tag))}
                />
            )}
            <details open={open || dragging}>
                <summary onClick={(event) => { event.preventDefault(); setOpen(!open); }} className="px-1 text-sm cursor-pointer">{board ? board.name : t("discover.toBoard")}</summary>
                {(open || dragging) && (
                    <div className="flex flex-col pt-2 h-56">
                        <BoardSearchList renderBoard={(item) => (
                            <ImageDropTarget onDropImages={onDropOnBoard && ((ids) => onDropOnBoard(item, ids))} className="rounded-lg">
                                <button type="button" aria-pressed={board?.id === item.id} onClick={() => setChosen(board?.id === item.id ? null : item)} className="flex justify-between items-center hover:bg-surface-20 px-3 py-2 rounded-lg w-full text-left">
                                    <span className="truncate">{item.name}</span>{board?.id === item.id && <Check size={16} />}
                                </button>
                            </ImageDropTarget>
                        )} />
                    </div>
                )}
            </details>
            {!dragging && <>
                <button type="button" disabled={saving || disabled || (needsChoice && !board && allTags.length === 0)} onClick={() => void saveAll()} className={`tabular-nums ${primaryButton}`}>
                    {saving ? t("discover.saving", { done: progress, total: count }) : t("discover.save", { count })}
                </button>
                {children}
            </>}
        </aside>
    );
}
