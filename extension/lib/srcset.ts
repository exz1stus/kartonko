/** Returns the address of the largest image in a srcset, if it has any. */
export function largestInSrcset(srcset: string): string | undefined {
    let best: { url: string; size: number } | undefined;
    // Addresses may contain commas, but not start or end with one.
    const candidates = srcset.matchAll(
        /([^\s,]\S*[^\s,]|[^\s,])(?:\s+([\d.]+)[wx])?\s*(?:,|$)/g,
    );
    for (const [, url, descriptor] of candidates) {
        if (!url) continue;
        const size = descriptor ? Number(descriptor) : 1;
        if (!best || size > best.size) best = { url, size };
    }
    return best?.url;
}
