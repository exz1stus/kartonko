const MAX_BYTES = 32 * 1024 * 1024;
const MAX_FILES = 12;

/** The items from `start` that fit into one request, and at least one. */
export function takeBatch<T extends { file: { size: number } }>(items: T[], start = 0): T[] {
    const batch: T[] = [];
    let bytes = 0;
    for (const item of items.slice(start, start + MAX_FILES)) {
        bytes += item.file.size;
        if (batch.length > 0 && bytes > MAX_BYTES) break;
        batch.push(item);
    }
    return batch;
}
