import { RefObject, useCallback, useEffect, useRef, useState } from "react";
import { listUploadedDiscoverItems } from "@/lib/api/generated/client";
import { FeedItem } from "@/lib/discover/feed";

/** Images come in bursts, so wait for more of them before asking. */
const LOAD_DELAY_MS = 300;
const CHECK_MS = 5000;
/** How old an answer may get while its image is on screen. */
const ANSWER_AGE_MS = 30_000;
/** The most items that the server compares at once. */
const MAX_ITEMS = 50;

const keyOf = ({ sourceId, item }: FeedItem) => `${sourceId}/${item.id}`;

/**
 * Finds the images of a feed that look the same as an uploaded one. Only images
 * that have loaded are compared, so this never slows them down.
 */
export default function useUploadedItems(scrollRef: RefObject<HTMLElement | null>, byNumber: Map<number, FeedItem>) {
    const [found, setFound] = useState<Map<string, { version: string; imageId: number }>>(new Map());
    const asked = useRef(new Map<string, { version: string; at: number }>());
    const timer = useRef<ReturnType<typeof setTimeout>>(undefined);

    const check = useCallback(async () => {
        const view = scrollRef.current?.getBoundingClientRect();
        if (!view || document.hidden) return;
        const due = new Map<number, FeedItem[]>();
        for (const card of scrollRef.current!.querySelectorAll<HTMLElement>("[data-gallery-image-id]")) {
            const entry = byNumber.get(Number(card.dataset.galleryImageId));
            const image = card.querySelector("img");
            if (!entry || entry.item.image_id || !image?.complete || !image.naturalWidth) continue;
            const last = asked.current.get(keyOf(entry));
            if (last?.version === entry.item.version) {
                if (Date.now() - last.at < ANSWER_AGE_MS) continue;
                const rect = card.getBoundingClientRect();
                if (rect.bottom <= view.top || rect.top >= view.bottom) continue;
            }
            due.set(entry.sourceId, [...due.get(entry.sourceId) ?? [], entry]);
            asked.current.set(keyOf(entry), { version: entry.item.version, at: Date.now() });
        }
        for (const [sourceId, entries] of due) {
            for (let start = 0; start < entries.length; start += MAX_ITEMS) {
                const batch = entries.slice(start, start + MAX_ITEMS);
                try {
                    const uploaded = await listUploadedDiscoverItems(sourceId, { item: batch.map(({ item }) => item.id) });
                    const imageIds = new Map(uploaded.map((match) => [match.item_id, match.image_id]));
                    setFound((current) => {
                        const next = new Map(current);
                        for (const entry of batch) {
                            const imageId = imageIds.get(entry.item.id);
                            if (imageId) next.set(keyOf(entry), { version: entry.item.version, imageId });
                            else next.delete(keyOf(entry));
                        }
                        return next;
                    });
                } catch (cause) {
                    console.error(cause); // Only a hint. Asked again later.
                }
            }
        }
    }, [scrollRef, byNumber]);

    const latestCheck = useRef(check);
    useEffect(() => { latestCheck.current = check; }, [check]);
    useEffect(() => {
        const interval = setInterval(() => void latestCheck.current(), CHECK_MS);
        return () => {
            clearInterval(interval);
            clearTimeout(timer.current);
        };
    }, []);

    /** For the load events of the images. */
    const onImageLoad = useCallback(() => {
        clearTimeout(timer.current);
        timer.current = setTimeout(() => void latestCheck.current(), LOAD_DELAY_MS);
    }, []);

    /** ID of the uploaded image that an item looks the same as. */
    const uploadedAs = useCallback((entry: FeedItem) => {
        const match = found.get(keyOf(entry));
        return match?.version === entry.item.version ? match.imageId : undefined;
    }, [found]);

    return { uploadedAs, onImageLoad };
}
