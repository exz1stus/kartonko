"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { getStreamDiscoverItemsUrl, listDiscoverItems } from "@/lib/api/generated/client";
import { DiscoverPageEvent } from "@/lib/api/generated/model";
import { applyPage, cursorsOf, Feed, FeedItem, LATEST, markSaved, mergeFeeds } from "@/lib/discover/feed";

/** How old an older page on screen may get. The server streams the newest one. */
const REFRESH_MS = 30_000;
/** Many posts have no images. Stop after this many pages that show nothing new. */
const MAX_EMPTY_PAGES = 5;

/**
 * Loads sources into one list and keeps it up to date while the tab is visible.
 * The sources must stay the same: use a key to change them.
 */
export default function useDiscoverFeed(sourceIds: number[], initialFeeds?: Map<number, Feed>) {
    const [ids] = useState(sourceIds);
    const [feeds, setFeeds] = useState<Map<number, Feed>>(() => initialFeeds ?? new Map());
    const [delayed, setDelayed] = useState<Set<number>>(new Set());
    const [loadingOlder, setLoadingOlder] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [paused, setPaused] = useState(false);
    const feedsRef = useRef(feeds);
    const readAt = useRef(new Map<string, number>());
    const busy = useRef(false);

    const update = useCallback((sourceId: number, change: (feed: Feed | null) => Feed | null) => {
        const changed = change(feedsRef.current.get(sourceId) ?? null);
        if (!changed) return;
        feedsRef.current = new Map(feedsRef.current).set(sourceId, changed);
        setFeeds(feedsRef.current);
    }, []);

    useEffect(() => {
        let events: EventSource | null = null;
        let retry: ReturnType<typeof setTimeout> | undefined;
        const connect = () => {
            clearTimeout(retry);
            events?.close();
            events = null;
            if (document.hidden) return;
            events = new EventSource(`/api${getStreamDiscoverItemsUrl({ source: ids })}`);
            events.addEventListener("page", (event) => {
                const { source_id, page }: DiscoverPageEvent = JSON.parse(event.data);
                update(source_id, (current) => applyPage(current, LATEST, page));
            });
            events.addEventListener("status", (event) => {
                const status: { source_id: number; delayed: boolean } = JSON.parse(event.data);
                setDelayed((current) => {
                    if (current.has(status.source_id) === status.delayed) return current;
                    const next = new Set(current);
                    if (status.delayed) next.add(status.source_id);
                    else next.delete(status.source_id);
                    return next;
                });
            });
            events.onerror = () => {
                setDelayed(new Set(ids));
                // The browser only connects again by itself if the server answered.
                if (events?.readyState === EventSource.CLOSED) retry = setTimeout(connect, 5000);
            };
        };
        connect();
        document.addEventListener("visibilitychange", connect);
        return () => {
            document.removeEventListener("visibilitychange", connect);
            clearTimeout(retry);
            events?.close();
        };
    }, [ids, update]);

    const loadOlder = useCallback(async () => {
        if (busy.current) return;
        busy.current = true;
        setLoadingOlder(true);
        setError(null);
        setPaused(false);
        try {
            const shown = mergeFeeds(feedsRef.current).items.length;
            for (let pages = 0; ; pages++) {
                const { items, nextSource } = mergeFeeds(feedsRef.current);
                if (nextSource === null || items.length > shown) break;
                if (pages === MAX_EMPTY_PAGES * ids.length) {
                    setPaused(true);
                    break;
                }
                const cursor = feedsRef.current.get(nextSource)!.next!;
                const page = await listDiscoverItems(nextSource, { before: cursor });
                readAt.current.set(`${nextSource}/${cursor}`, Date.now());
                update(nextSource, (current) => applyPage(current, cursor, page));
            }
        } catch (cause) {
            setError(cause instanceof Error ? cause.message : String(cause));
        } finally {
            busy.current = false;
            setLoadingOlder(false);
        }
    }, [ids, update]);

    /** Reads the older pages with these items again, unless that was just done. */
    const refreshItems = useCallback(async (items: FeedItem[]) => {
        if (document.hidden) return;
        for (const sourceId of new Set(items.map((entry) => entry.sourceId))) {
            const feed = feedsRef.current.get(sourceId);
            if (!feed) continue;
            const itemIds = items.filter((entry) => entry.sourceId === sourceId).map(({ item }) => item.id);
            for (const cursor of cursorsOf(feed, itemIds)) {
                const key = `${sourceId}/${cursor}`;
                if (Date.now() - (readAt.current.get(key) ?? 0) < REFRESH_MS) continue;
                readAt.current.set(key, Date.now());
                try {
                    const page = await listDiscoverItems(sourceId, { before: cursor });
                    update(sourceId, (current) => applyPage(current, cursor, page));
                } catch (cause) {
                    console.error(cause); // Tried again later.
                }
            }
        }
    }, [update]);

    const setSaved = useCallback(({ sourceId, item }: FeedItem, imageId: number) =>
        update(sourceId, (current) => current && markSaved(current, item.id, imageId)), [update]);

    const merged = useMemo(() => mergeFeeds(feeds), [feeds]);
    return {
        feeds,
        items: merged.items,
        hasOlder: merged.nextSource !== null,
        loaded: feeds.size > 0,
        delayed,
        loadingOlder,
        error,
        paused,
        loadOlder,
        refreshItems,
        setSaved,
    };
}
