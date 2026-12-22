/**
 * Appends a page to already loaded items, skipping ids that are already there.
 * Offset paging repeats items when new ones are added at the top between requests.
 */
export function appendUnique<T extends { id: string | number }>(current: T[], page: T[]): T[] {
    const seen = new Set(current.map((item) => item.id));
    return [
        ...current,
        ...page.filter((item) => {
            if (seen.has(item.id)) return false;
            seen.add(item.id);
            return true;
        }),
    ];
}
