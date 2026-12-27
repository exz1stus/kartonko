"use client";

import { useEffect, useLayoutEffect, useRef } from "react";
import { toast } from "sonner";
import { useTranslations } from "@/contexts/LocaleContext";
import { deleteBoardImage } from "@/lib/api/generated/client";
import { changeTags } from "@/lib/image/changeTags";
import { Removal, useGallerySelection } from "./useGallerySelection";

interface Options {
    /** The gallery only shows images with these. */
    tags?: string[];
    /** The images do not match the tags any more. */
    onUntagged: (ids: number[]) => void;
    /** Set if the user may take images off the board of the gallery. */
    board?: { id: number; name: string };
    onRemoved?: (ids: number[]) => void;
}

/** Removes images from a board, and tells the user how it went. */
export async function removeFromBoard(boardId: number, ids: number[]) {
    const results = await Promise.allSettled(ids.map((id) => deleteBoardImage(boardId, id)));
    return {
        removed: ids.filter((_, index) => results[index].status === "fulfilled"),
        failed: ids.filter((_, index) => results[index].status === "rejected"),
    };
}

/** Lets the Delete key take images out of what a gallery shows, besides deleting them. */
export default function useRemovals(scope: string, { tags = [], onUntagged, board, onRemoved }: Options) {
    const { t } = useTranslations();
    const setRemovals = useGallerySelection(scope, (state) => state.setRemovals);
    const latest = useRef({ t, onUntagged, onRemoved });
    useLayoutEffect(() => { latest.current = { t, onUntagged, onRemoved }; });
    const tagKey = JSON.stringify([...new Set(tags)]);
    const boardId = board?.id;
    const boardName = board?.name ?? "";

    useEffect(() => {
        const removals: Removal[] = (JSON.parse(tagKey) as string[]).map((tag) => ({
            key: `tag:${tag}`,
            label: t("gallery.removeTag", { name: tag }),
            needsOwner: true,
            run: async (ids) => {
                const { t, onUntagged } = latest.current;
                const { changed, failed } = await changeTags(ids, (tags) => tags.filter((name) => name !== tag));
                if (changed.length > 0) toast.success(t("gallery.tagRemoved", { name: tag, count: changed.length }));
                if (failed.length > 0) toast.error(t("gallery.tagFailed", { count: failed.length }));
                onUntagged(changed);
                return failed;
            },
        }));
        if (boardId !== undefined) removals.unshift({
            key: "board",
            label: t("gallery.removeFromBoard", { name: boardName }),
            needsOwner: false,
            run: async (ids) => {
                const { t, onRemoved } = latest.current;
                const { removed, failed } = await removeFromBoard(boardId, ids);
                if (removed.length > 0) toast.success(t("boards.removed", { count: removed.length, name: boardName }));
                if (failed.length > 0) toast.error(t("boards.removeFailed", { count: failed.length }));
                onRemoved?.(removed);
                return failed;
            },
        });
        setRemovals(removals);
        return () => setRemovals([]);
    }, [boardId, boardName, setRemovals, t, tagKey]);
}
