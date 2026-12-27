interface Merged<T> {
    items: T[];
    /** How many at the start are new. */
    added: number;
    /** Undefined if that did not change. */
    reachedEnd?: boolean;
}

/**
 * Puts a new first page into a list that was loaded before. Items that are gone
 * from the page are removed, unchanged ones stay the same objects. Null if the
 * page does not reach the known items, so that some between are missing.
 */
export function mergeNewest<T extends { id: string | number }>(current: T[], page: T[], limit: number): Merged<T> | null {
    const known = new Map(current.map((item, index) => [item.id, index]));
    const first = page.findIndex((item) => known.has(item.id));
    const complete = page.length < limit;
    if (first === -1 && current.length > 0 && !complete) return null;

    const last = Math.max(-1, ...page.map((item) => known.get(item.id) ?? -1));
    const older = complete ? [] : current.slice(last + 1);
    const items = [
        ...page.map((item) => {
            const index = known.get(item.id);
            return index !== undefined && JSON.stringify(current[index]) === JSON.stringify(item) ? current[index] : item;
        }),
        ...older,
    ];
    return {
        items,
        added: first === -1 ? page.length : first,
        reachedEnd: complete ? true : older.length === 0 ? false : undefined,
    };
}
