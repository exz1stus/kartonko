"use client";

import { toast } from "sonner";
import { useTranslations } from "@/contexts/LocaleContext";
import ApiError from "@/lib/api/error";
import { saveDiscoverItem } from "@/lib/api/generated/client";
import { ImageDuplicate, ImageDuplicateError } from "@/lib/api/generated/model";
import { FeedItem } from "@/lib/discover/feed";
import useDuplicateDialog from "./useDuplicateDialog";

interface Options {
    tags?: string[];
    onProgress?: (done: number) => void;
}

/** Returns a function that saves items without a name, one after another, and tells how it went. */
export default function useSaveDiscoverItems(getSrc: (entry: FeedItem) => string, onSaved: (entry: FeedItem, imageId: number) => void) {
    const { t } = useTranslations();
    const confirmDifferent = useDuplicateDialog();

    return async (items: FeedItem[], { tags = [], onProgress }: Options = {}) => {
        const imageIds: number[] = [];
        const similar: { entry: FeedItem; duplicates: ImageDuplicate[] }[] = [];
        const failed: FeedItem[] = [];
        let existing = 0;
        let lastError = "";

        const save = async (entry: FeedItem, notDuplicateOf?: number[]) => {
            try {
                const result = await saveDiscoverItem(entry.sourceId, entry.item.id, { tags, not_duplicate_of: notDuplicateOf });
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

        for (const [index, entry] of items.entries()) {
            await save(entry);
            onProgress?.(index + 1);
        }
        // Questions come last, so that nothing waits for an answer.
        for (const { entry, duplicates } of similar) {
            if (await confirmDifferent(getSrc(entry), duplicates)) await save(entry, duplicates.map(({ image }) => image.id));
        }

        if (imageIds.length > existing) toast.success(t("discover.saved", { count: imageIds.length - existing }));
        if (existing > 0) toast.message(t("discover.existing", { count: existing }));
        if (failed.length > 0) toast.error(t("discover.failed", { count: failed.length, error: lastError }));
        return { imageIds, failed };
    };
}
