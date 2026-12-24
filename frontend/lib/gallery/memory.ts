/** Lists can be long, so only the ones left last are kept. */
const MAX_ENTRIES = 20;

/** Lives as long as the tab. Only write to it in the browser, the server shares it. */
const entries = new Map<string, unknown>();

export function recall<T>(key: string): T | undefined {
    return entries.get(key) as T | undefined;
}

/** Null forgets the entry. */
export function remember<T>(key: string, value: T | null) {
    entries.delete(key);
    if (value === null) return;
    entries.set(key, value);
    if (entries.size > MAX_ENTRIES) entries.delete(entries.keys().next().value!);
}

/** The next user of this tab must not see any of it. */
export function forgetAll() {
    entries.clear();
}
