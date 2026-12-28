"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { Trash2 } from "lucide-react";
import { toast } from "sonner";
import { dangerButton } from "@/components/controls";
import { useChoice } from "@/contexts/AlertDialogContext";
import { useAuth } from "@/contexts/AuthContext";
import { useTranslations } from "@/contexts/LocaleContext";
import { isFirstSweep, useActiveGalleryScope, useGallerySelection } from "@/hooks/useGallerySelection";
import ApiError from "@/lib/api/error";
import { deleteImage, getImage } from "@/lib/api/generated/client";
import { DISCOVER_SCOPE } from "@/lib/discover/selection";
import { addImagesToBoard } from "@/lib/image/addImagesToBoard";
import { changeTags } from "@/lib/image/changeTags";
import { notifyImagesDeleted } from "@/lib/image/deletedImages";
import { hasDialog, isCommand, isTyping } from "@/lib/keys";
import SelectionTray from "./SelectionTray";

const DELETE = "delete";

/** Deletes an image. Fine if somebody else was faster. */
async function deleteOne(id: number): Promise<boolean> {
    try {
        await deleteImage(id);
        return true;
    } catch {
        try {
            await getImage(id);
            return false;
        } catch (error) {
            return error instanceof ApiError && error.status === 404;
        }
    }
}

/** What to do with the selected or dragged images of any gallery with uploaded ones. */
export default function ImageTray() {
    const { user } = useAuth();
    const scope = useActiveGalleryScope((state) => state.scope);
    const selectedIds = useGallerySelection(scope, (state) => state.selectedIds);
    const draggingIds = useGallerySelection(scope, (state) => state.draggingIds);
    const firstSweep = useGallerySelection(scope, isFirstSweep);
    // Selected there are images that are not uploaded, so their IDs mean nothing here.
    if (scope === DISCOVER_SCOPE) return null;
    if (!user || firstSweep || (selectedIds.length === 0 && draggingIds.length === 0)) return null;
    return <ImageTrayContent key={scope} scope={scope} selectedIds={selectedIds} draggingIds={draggingIds} />;
}

function ImageTrayContent({ scope, selectedIds, draggingIds }: { scope: string; selectedIds: number[]; draggingIds: number[] }) {
    const { t } = useTranslations();
    const { user } = useAuth();
    const choose = useChoice();
    const clear = useGallerySelection(scope, (state) => state.clear);
    const selectMany = useGallerySelection(scope, (state) => state.selectMany);
    const imageOwners = useGallerySelection(scope, (state) => state.imageOwners);
    const removals = useGallerySelection(scope, (state) => state.removals);
    const [busy, setBusy] = useState(false);
    const pending = useRef(false);
    const canEdit = !!user && selectedIds.every((id) => user.privilege === "Moderator" || imageOwners[id] === user.id);
    const possible = removals.filter((removal) => canEdit || !removal.needsOwner);
    const canDelete = selectedIds.length > 0 && (canEdit || possible.length > 0);

    const deleteAll = useCallback(async (ids: number[]) => {
        const toastId = toast.loading(t("gallery.deleting", { done: 0, total: ids.length }));
        const failed: number[] = [];
        for (const [index, id] of ids.entries()) {
            if (await deleteOne(id)) notifyImagesDeleted([id]);
            else failed.push(id);
            toast.loading(t("gallery.deleting", { done: index + 1, total: ids.length }), { id: toastId });
        }
        const done = ids.length - failed.length;
        if (failed.length > 0) toast.error(t("gallery.deletedPartial", { done, total: ids.length, failed: failed.length }), { id: toastId });
        else toast.success(t("gallery.deleted", { count: done }), { id: toastId });
        return failed;
    }, [t]);

    /** Asks what Delete means, because a gallery can show images that are also elsewhere. */
    const removeSelected = useCallback(async () => {
        if (!canDelete || pending.current) return;
        pending.current = true;
        try {
            const count = selectedIds.length;
            const choice = await choose(canEdit ? t("gallery.deleteHelp") : t("gallery.removeHelp"), {
                title: possible.length > 0 ? t("gallery.deleteTitle", { count }) : t("gallery.deleteConfirm", { count }),
                choices: [
                    ...possible.map(({ key, label }) => ({ value: key, label })),
                    ...(canEdit ? [{ value: DELETE, label: t("gallery.deleteFromServer"), danger: true }] : []),
                ],
            });
            if (choice === null) return;
            setBusy(true);
            const removal = possible.find(({ key }) => key === choice);
            const left = removal ? await removal.run(selectedIds) : await deleteAll(selectedIds);
            if (left.length > 0) selectMany(left);
            else clear();
        } finally {
            setBusy(false);
            pending.current = false;
        }
    }, [canDelete, canEdit, choose, clear, deleteAll, possible, selectMany, selectedIds, t]);

    useEffect(() => {
        const onKeyDown = (event: KeyboardEvent) => {
            if (!canDelete || event.key !== "Delete" || event.repeat || isCommand(event) || event.altKey ||
                isTyping(event.target) || hasDialog()) return;
            event.preventDefault();
            void removeSelected();
        };
        window.addEventListener("keydown", onKeyDown);
        return () => window.removeEventListener("keydown", onKeyDown);
    }, [canDelete, removeSelected]);

    const dropOnBoard = async (board: { id: number; name: string }, ids: number[]) => {
        const { added, already, failed } = await addImagesToBoard(board.id, ids);
        if (failed) toast.error(t("boards.addFailed", { count: failed, name: board.name }));
        if (added.length) toast.success(t("boards.added", { count: added.length, name: board.name }));
        if (already) toast.message(t("boards.alreadyAdded", { count: already, name: board.name }));
        if (!failed) clear();
    };

    const save = async (tags: string[], onProgress: (done: number) => void) => {
        if (tags.length === 0) return { imageIds: selectedIds, failed: [] };
        const { changed, failed } = await changeTags(selectedIds, (current) => [...current, ...tags], onProgress);
        if (changed.length > 0) toast.success(t("gallery.tagged", { count: changed.length }));
        if (failed.length > 0) toast.error(t("gallery.tagFailed", { count: failed.length }));
        return { imageIds: changed, failed };
    };

    return (
        <SelectionTray
            scope={scope}
            count={draggingIds.length || selectedIds.length}
            canTag={canEdit}
            needsChoice
            disabled={busy}
            save={save}
            onDropOnBoard={(board, ids) => void dropOnBoard(board, ids)}
            dragging={draggingIds.length > 0}
        >
            <button type="button" disabled={!canDelete || busy} onClick={() => void removeSelected()} className={dangerButton}>
                <Trash2 size={16} />{t(possible.length > 0 ? "gallery.removeOrDelete" : "gallery.deleteSelected")}<kbd className="font-normal text-xs pointer-coarse:hidden">Del</kbd>
            </button>
            {!canEdit && <p className="text-muted-foreground text-xs">{t("gallery.youCanOnlyEditOwn")}</p>}
        </SelectionTray>
    );
}
