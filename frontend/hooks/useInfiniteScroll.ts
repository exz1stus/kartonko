"use client";
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { useInView } from "react-intersection-observer";
import useGalleryPlace, { Anchor } from "@/hooks/useGalleryPlace";
import { appendUnique } from "@/lib/appendUnique";
import { recall, remember } from "@/lib/gallery/memory";

interface Props<TQuery, TItem> {
    fetchFn: (query: TQuery, cursor: number, limit: number) => Promise<TItem[]>;
    query: TQuery;
    requestSize?: number;
    initRequestSize?: number;
    initialItems?: TItem[];
    initialReachedEnd?: boolean;
    /** Remembers the place in every search of this page. Needs gridRef. */
    page?: string;
}

/** The server does not return more at once. */
const MAX_PAGE = 100;

/** Where a list was left. */
interface Place<TItem> {
    items: TItem[];
    reachedEnd: boolean;
    anchors: Anchor[];
}

const placeKey = (page: string, queryKey: string) => `place:${page}:${queryKey}`;

export default function useInfiniteScroll<TQuery, TItem extends { id: string | number }>({
    fetchFn,
    query,
    requestSize = 30,
    initRequestSize = 40,
    initialItems = [],
    initialReachedEnd = false,
    page,
}: Props<TQuery, TItem>) {
    const [saved] = useState(() => page ? recall<Place<TItem>>(placeKey(page, JSON.stringify(query))) : undefined);
    if (saved) {
        initialItems = saved.items;
        initialReachedEnd = saved.reachedEnd;
    }
    const { anchors, gridRef } = useGalleryPlace(saved?.anchors);
    const [items, setItems] = useState<TItem[]>(initialItems);
    const [loading, setLoading] = useState(false);
    const [reachedEnd, setReachedEnd] = useState(initialReachedEnd);
    const [error, setError] = useState<string | null>(null);

    const fetchingRef = useRef(false);
    const reachedEndRef = useRef(initialReachedEnd);
    const loadingRef = useRef(false);
    const errorRef = useRef(false);
    const cursorRef = useRef(initialItems.length);
    const fetchIdRef = useRef(0);
    const queryRef = useRef(query);
    const queryKeyRef = useRef(JSON.stringify(query));

    const fetchItems = useCallback(
        async (query: TQuery, limit: number, reload = false) => {
            if (fetchingRef.current || (!reload && (reachedEndRef.current || errorRef.current))) return;

            const cursor = reload ? 0 : cursorRef.current;
            cursorRef.current = cursor + limit;
            fetchingRef.current = true;
            loadingRef.current = true;
            const myFetchId = fetchIdRef.current;
            setLoading(true);

            try {
                const pages = [];
                for (let offset = 0; offset < limit; offset += MAX_PAGE)
                    pages.push(fetchFn(query, cursor + offset, Math.min(MAX_PAGE, limit - offset)));
                const data = (await Promise.all(pages)).flatMap((page) => page ?? []);
                if (myFetchId !== fetchIdRef.current) return;
                setError(null);
                setItems((prev) => appendUnique(reload ? [] : prev, data));
                reachedEndRef.current = data.length < limit;
                setReachedEnd(reachedEndRef.current);
            } catch (error) {
                console.error("useInfiniteScroll fetch error:", error);
                // The saved items are still there if reading them again fails.
                if (myFetchId === fetchIdRef.current && !reload) {
                    cursorRef.current = cursor;
                    errorRef.current = true;
                    setError(error instanceof Error ? error.message : "Could not load results");
                }
            } finally {
                if (myFetchId === fetchIdRef.current) {
                    fetchingRef.current = false;
                    loadingRef.current = false;
                    setLoading(false);
                }
            }
        },
        [fetchFn],
    );

    // Sentinel — place <div ref={sentinelRef} /> at the bottom of your list,
    // inside the scrollable container. That's all you need.
    const { ref: sentinelRef, inView } = useInView({
        threshold: 0,
        rootMargin: "400px",
    });

    const savePlace = useRef(() => {});
    useLayoutEffect(() => {
        savePlace.current = () => {
            if (page) remember<Place<TItem>>(placeKey(page, queryKeyRef.current), anchors.current.length
                ? { items, reachedEnd: reachedEndRef.current, anchors: anchors.current }
                : null);
        };
    });
    useLayoutEffect(() => () => savePlace.current(), []);

    // Reset and re-fetch when query changes
    useEffect(() => {
        const queryKey = JSON.stringify(query);
        if (queryKey === queryKeyRef.current) return;
        savePlace.current();
        queryKeyRef.current = queryKey;
        const place = page ? recall<Place<TItem>>(placeKey(page, queryKey)) : undefined;
        anchors.current = place?.anchors ?? [];

        queryRef.current = query;
        fetchIdRef.current++;
        fetchingRef.current = false;
        loadingRef.current = false;
        reachedEndRef.current = false;
        errorRef.current = false;
        cursorRef.current = 0;

        setItems(place?.items ?? []);
        setReachedEnd(false);
        setError(null);
        if (place) fetchItems(query, place.items.length, true);
        else fetchItems(query, requestSize);
    }, [anchors, fetchItems, page, query, requestSize]);

    // Initial fetch
    useEffect(() => {
        if (saved) {
            // Shows what was added, changed or deleted since.
            fetchItems(query, saved.items.length, true);
            return;
        }
        if (initialItems.length > 0) return;
        fetchItems(query, initRequestSize);
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    // Fires when sentinel enters view (user scrolled down, or content doesn't fill screen)
    useEffect(() => {
        if (!inView || loadingRef.current || reachedEndRef.current || errorRef.current) return;
        fetchItems(queryRef.current, requestSize);
    }, [inView, fetchItems, requestSize]);

    // inView won't re-fire if it's already true when loading ends (sentinel
    // stayed visible the whole time). Re-check manually after each fetch.
    useEffect(() => {
        if (loading || !inView || reachedEndRef.current || errorRef.current) return;
        fetchItems(queryRef.current, requestSize);
    }, [loading, inView, fetchItems, requestSize]);

    const retry = () => {
        errorRef.current = false;
        setError(null);
        fetchItems(queryRef.current, requestSize);
    };

    const refresh = () => {
        fetchIdRef.current++;
        fetchingRef.current = false;
        loadingRef.current = false;
        reachedEndRef.current = false;
        errorRef.current = false;
        cursorRef.current = 0;
        setItems([]);
        setReachedEnd(false);
        setError(null);
        fetchItems(queryRef.current, requestSize);
    };

    const removeItems = (predicate: (item: TItem) => boolean) => {
        const removed = items.filter(predicate).length;
        if (removed === 0) return 0;
        setItems((current) => current.filter((item) => !predicate(item)));
        if (removed > 0) cursorRef.current = Math.max(0, cursorRef.current - removed);
        return removed;
    };

    return { items, loading, reachedEnd, error, retry, refresh, removeItems, sentinelRef, gridRef };
}
