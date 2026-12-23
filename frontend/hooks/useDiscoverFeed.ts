"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { listDiscoverItems } from "@/lib/api/generated/client";
import { DiscoverPage } from "@/lib/api/generated/model";
import { applyPage, cursorsOf, Feed, LATEST, markSaved } from "@/lib/discover/feed";

/** How old an older page on screen may get. The server streams the newest one. */
const REFRESH_MS = 30_000;
/** Many posts have no images. Stop after this many such pages in a row. */
const MAX_EMPTY_PAGES = 5;

/** Loads a source and keeps it up to date while the tab is visible. */
export default function useDiscoverFeed(sourceId: number) {
    const [feed, setFeed] = useState<Feed | null>(null);
    const [delayed, setDelayed] = useState(false);
    const [loadingOlder, setLoadingOlder] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [paused, setPaused] = useState(false);
    const feedRef = useRef<Feed | null>(null);
    const readAt = useRef(new Map<string, number>());
    const busy = useRef(false);

    const update = useCallback((change: (feed: Feed | null) => Feed | null) => {
        feedRef.current = change(feedRef.current);
        setFeed(feedRef.current);
    }, []);

    useEffect(() => {
        let events: EventSource | null = null;
        const connect = () => {
            events?.close();
            events = null;
            if (document.hidden) return;
            events = new EventSource(`/api/discover/sources/${sourceId}/events`);
            events.addEventListener("page", (event) => {
                const page: DiscoverPage = JSON.parse(event.data);
                update((current) => applyPage(current, LATEST, page));
            });
            events.addEventListener("status", (event) => setDelayed(JSON.parse(event.data).delayed));
            events.onerror = () => {
                setDelayed(true);
                // The browser only connects again by itself if the server answered.
                if (events?.readyState === EventSource.CLOSED) retry = setTimeout(connect, 5000);
            };
        };
        let retry: ReturnType<typeof setTimeout> | undefined;
        const onVisibility = () => {
            clearTimeout(retry);
            connect();
        };
        connect();
        document.addEventListener("visibilitychange", onVisibility);
        return () => {
            document.removeEventListener("visibilitychange", onVisibility);
            clearTimeout(retry);
            events?.close();
        };
    }, [sourceId, update]);

    const loadOlder = useCallback(async () => {
        if (busy.current) return;
        busy.current = true;
        setLoadingOlder(true);
        setError(null);
        setPaused(false);
        try {
            for (let empty = 0; feedRef.current?.next; empty++) {
                if (empty === MAX_EMPTY_PAGES) {
                    setPaused(true);
                    break;
                }
                const cursor = feedRef.current.next;
                const page = await listDiscoverItems(sourceId, { before: cursor });
                readAt.current.set(cursor, Date.now());
                update((current) => applyPage(current, cursor, page));
                if (page.items.length > 0) break;
            }
        } catch (cause) {
            setError(cause instanceof Error ? cause.message : String(cause));
        } finally {
            busy.current = false;
            setLoadingOlder(false);
        }
    }, [sourceId, update]);

    /** Reads the older pages with these items again, unless that was just done. */
    const refreshItems = useCallback(async (ids: string[]) => {
        if (!feedRef.current || document.hidden) return;
        for (const cursor of cursorsOf(feedRef.current, ids)) {
            if (Date.now() - (readAt.current.get(cursor) ?? 0) < REFRESH_MS) continue;
            readAt.current.set(cursor, Date.now());
            try {
                const page = await listDiscoverItems(sourceId, { before: cursor });
                update((current) => applyPage(current, cursor, page));
            } catch (cause) {
                console.error(cause); // Tried again later.
            }
        }
    }, [sourceId, update]);

    const setSaved = useCallback((id: string, imageId: number) =>
        update((current) => current && markSaved(current, id, imageId)), [update]);

    return { feed, delayed, loadingOlder, error, paused, loadOlder, refreshItems, setSaved };
}
