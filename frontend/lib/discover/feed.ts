import { DiscoverItem, DiscoverPage } from "@/lib/api/generated/model";

/** Cursor of the page with the newest posts. */
export const LATEST = "";

/** The posts of a source that are loaded so far. */
export interface Feed {
    /** Newest first. */
    items: DiscoverItem[];
    /** Items of every loaded page by its cursor. */
    pages: Record<string, string[]>;
    /** Cursor of the next older page, or null at the end. */
    next: string | null;
    /** The newest page as it was read last. */
    latest: DiscoverPage;
}

const time = (value: string) => new Date(value).getTime();

const byNewest = (a: DiscoverItem, b: DiscoverItem) =>
    time(b.posted_at) - time(a.posted_at) || a.id.localeCompare(b.id, undefined, { numeric: true });

/**
 * Merges a page that was read just now. The same page may be read again, which
 * adds, changes and removes items.
 */
export function applyPage(feed: Feed | null, cursor: string, page: DiscoverPage): Feed | null {
    const latest = cursor === LATEST;
    // So much is new that the pages no longer connect, for example after sleep.
    const disconnected = latest && feed !== null && time(page.since) > time(feed.latest.until);
    if (feed === null || disconnected) {
        if (!latest) return null;
        return {
            items: [...page.items].sort(byNewest),
            pages: { [LATEST]: page.items.map((item) => item.id) },
            next: page.before || null,
            latest: page,
        };
    }

    const present = new Set(page.items.map((item) => item.id));
    const before = new Set(feed.pages[cursor]);
    const since = time(page.since);
    const until = time(page.until);
    const kept = feed.items.filter((item) => {
        if (present.has(item.id)) return false;
        // Older items only left this page because newer posts were added.
        const posted = time(item.posted_at);
        const inRange = posted >= since && (latest || posted <= until || before.has(item.id));
        return !inRange;
    });
    return {
        items: [...kept, ...page.items].sort(byNewest),
        pages: { ...feed.pages, [cursor]: [...present] },
        next: cursor === feed.next ? page.before || null : feed.next,
        latest: latest ? page : feed.latest,
    };
}

/** Cursors of the older pages that have to be read to refresh these items. */
export function cursorsOf(feed: Feed, ids: string[]): string[] {
    const cursors = new Set<string>();
    for (const id of ids) {
        if (feed.pages[LATEST].includes(id)) continue; // Kept up to date by the server.
        const cursor = Object.keys(feed.pages).find((key) => feed.pages[key].includes(id));
        // Items that were pushed out of the newest page come right after it.
        if (cursor ?? feed.latest.before) cursors.add(cursor ?? feed.latest.before);
    }
    return [...cursors];
}

export function markSaved(feed: Feed, id: string, imageId: number): Feed {
    return { ...feed, items: feed.items.map((item) => item.id === id ? { ...item, image_id: imageId } : item) };
}
