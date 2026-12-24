import { RefObject, useCallback, useEffect, useRef, useState } from "react";
import { listUploadedDiscoverItems } from "@/lib/api/generated/client";
import { FeedItem } from "@/lib/discover/feed";

/** Images come in bursts. Ask about those that load within this time together. */
const LOAD_DELAY_MS = 100;
const CHECK_MS = 5000;
/** How old an answer may get while its image is on screen. */
const ANSWER_AGE_MS = 30_000;
/** Few, because an answer waits for the slowest image in it. */
const BATCH_SIZE = 6;
const MAX_REQUESTS = 4;

const keyOf = ({ sourceId, item }: FeedItem) => `${sourceId}/${item.id}`;

/**
 * Finds the images of a feed that look the same as an uploaded one. Only images
 * that have loaded are compared, so this never slows them down.
 */
export default function useUploadedItems(scrollRef: RefObject<HTMLElement | null>, byNumber: Map<number, FeedItem>) {
    const [found, setFound] = useState<Map<string, { version: string; imageId: number }>>(new Map());
    const asked = useRef(new Map<string, { version: string; at: number }>());
    const queue = useRef<FeedItem[][]>([]);
    const requests = useRef(0);
    const timer = useRef<ReturnType<typeof setTimeout>>(undefined);

    const ask = useCallback(async () => {
        if (requests.current >= MAX_REQUESTS) return;
        requests.current++;
        for (let batch = queue.current.shift(); batch; batch = queue.current.shift()) {
            const entries = batch;
            try {
                const uploaded = await listUploadedDiscoverItems(entries[0].sourceId, { item: entries.map(({ item }) => item.id) });
                const imageIds = new Map(uploaded.map((match) => [match.item_id, match.image_id]));
                setFound((current) => {
                    const changed = entries.filter((entry) => {
                        const known = current.get(keyOf(entry));
                        return known?.imageId !== imageIds.get(entry.item.id) || (known && known.version !== entry.item.version);
                    });
                    if (!changed.length) return current;
                    const next = new Map(current);
                    for (const entry of changed) {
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
        requests.current--;
    }, []);

    const check = useCallback(() => {
        const view = scrollRef.current?.getBoundingClientRect();
        if (!view || document.hidden) return;
        const visible = new Map<number, FeedItem[]>();
        const others = new Map<number, FeedItem[]>();
        for (const card of scrollRef.current!.querySelectorAll<HTMLElement>("[data-gallery-image-id]")) {
            const entry = byNumber.get(Number(card.dataset.galleryImageId));
            const image = card.querySelector("img");
            if (!entry || entry.item.image_id || !image?.complete || !image.naturalWidth) continue;
            const rect = card.getBoundingClientRect();
            const onScreen = rect.bottom > view.top && rect.top < view.bottom;
            const last = asked.current.get(keyOf(entry));
            if (last?.version === entry.item.version) {
                if (Date.now() - last.at < ANSWER_AGE_MS || !onScreen) continue;
            }
            const due = onScreen ? visible : others;
            due.set(entry.sourceId, [...due.get(entry.sourceId) ?? [], entry]);
            asked.current.set(keyOf(entry), { version: entry.item.version, at: Date.now() });
        }
        const batches = (due: Map<number, FeedItem[]>) => [...due.values()].flatMap((entries) =>
            Array.from({ length: Math.ceil(entries.length / BATCH_SIZE) }, (_, i) => entries.slice(i * BATCH_SIZE, (i + 1) * BATCH_SIZE)));
        queue.current = [...batches(visible), ...queue.current, ...batches(others)];
        for (let i = 0; i < Math.min(MAX_REQUESTS, queue.current.length); i++) void ask();
    }, [ask, scrollRef, byNumber]);

    const latestCheck = useRef(check);
    useEffect(() => { latestCheck.current = check; }, [check]);
    useEffect(() => {
        const interval = setInterval(() => latestCheck.current(), CHECK_MS);
        return () => {
            clearInterval(interval);
            clearTimeout(timer.current);
            timer.current = undefined;
            queue.current = [];
        };
    }, []);

    /** For the load events of the images. */
    const onImageLoad = useCallback(() => {
        // Not started again by every image, or steady loading would put it off.
        timer.current ??= setTimeout(() => {
            timer.current = undefined;
            latestCheck.current();
        }, LOAD_DELAY_MS);
    }, []);

    /** ID of the uploaded image that an item looks the same as. */
    const uploadedAs = useCallback((entry: FeedItem) => {
        const match = found.get(keyOf(entry));
        return match?.version === entry.item.version ? match.imageId : undefined;
    }, [found]);

    return { uploadedAs, onImageLoad };
}
