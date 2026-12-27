"use client";
import { useEffect, useState } from "react";
import { useDebounce } from "use-debounce";
import { getImagesByQuery, getTags, listBoards, listUploaders } from "@/lib/api/generated/client";
import { suggestResolutions } from "@/lib/resolution";
import type { FilterKey } from "@/lib/searchLanguage";
import { visibilities } from "@/lib/visibility";

const LIMIT = 8;

export interface FilterValue {
    value: string;
    /** Shown instead of the value. */
    label?: string;
    /** Number of images, for tags, users and boards. */
    count?: number;
    /** Set for users; empty when they have no picture. */
    picture?: string;
    /** Set for images. */
    imageHash?: string;
}

/** Filters with a known set of values. semantic: and source: take any text. */
export type ListedKey = Exclude<FilterKey, "semantic" | "source">;
type LoadedKey = Exclude<ListedKey, "format" | "resolution" | "visibility">;
export const isListed = (key: FilterKey): key is ListedKey => key !== "semantic" && key !== "source";

const formats: FilterValue[] = [
    { value: "jpg", label: "JPG" },
    { value: "png", label: "PNG" },
    { value: "gif", label: "GIF" },
];

const loaders: Record<LoadedKey, (prefix: string) => Promise<FilterValue[]>> = {
    tag: async (prefix) =>
        (await getTags({ prefix, limit: LIMIT })).map((tag) => ({ value: tag.name, count: tag.image_count })),
    user: async (prefix) =>
        (await listUploaders({ prefix, limit: LIMIT })).map((user) => ({
            value: user.username,
            count: user.image_count,
            picture: user.picture_url,
        })),
    // Boards are found by any part of their name. Only its first word is looked
    // up, because the typed value no longer has the original punctuation.
    board: async (typed) =>
        (await listBoards({ name: typed.split("-")[0], limit: 50 })).map((board) => ({
            value: board.slug,
            label: board.name,
            count: board.image_count,
        })),
    // Images whose name starts with what was typed. The extension is left out
    // because the search language does not allow dots in a prefix.
    prefix: async (prefix) => {
        const images = await getImagesByQuery({ prefix, limit: LIMIT });
        const byName = new Map(images.map((image) => [image.filename.replace(/\.[^.]*$/, ""), image.hash]));
        return [...byName].map(([value, imageHash]) => ({ value, imageHash }));
    },
};

/**
 * Existing values of a filter that match what was typed. While the next
 * values load, the previous ones that still match stay visible.
 */
export default function useFilterValues(key: ListedKey | null, typed: string) {
    const loadedKey = key === "format" || key === "resolution" || key === "visibility" ? null : key;
    const [request] = useDebounce(loadedKey && `${loadedKey}:${typed}`, 120);
    const [loaded, setLoaded] = useState<{ request: string; key: ListedKey; values: FilterValue[] } | null>(null);

    useEffect(() => {
        if (!request) return;
        let cancelled = false;
        const separator = request.indexOf(":");
        const requestKey = request.slice(0, separator) as LoadedKey;
        loaders[requestKey](request.slice(separator + 1))
            .then((values) => { if (!cancelled) setLoaded({ request, key: requestKey, values }); })
            .catch((error) => console.error(`Could not load ${requestKey} suggestions:`, error));
        return () => { cancelled = true; };
    }, [request]);

    if (key === "format") return { values: formats.filter(({ value }) => value.startsWith(typed)), settled: true };
    if (key === "visibility") return { values: visibilities.filter((value) => value.startsWith(typed)).map((value): FilterValue => ({ value })), settled: true };
    // Not settled: a size can be valid without being suggested.
    if (key === "resolution") return { values: suggestResolutions(typed), settled: false };

    const values = key && loaded?.key === key
        ? loaded.values
            .filter(({ value }) => key === "board" ? value.includes(typed) : value.toLowerCase().startsWith(typed.toLowerCase()))
            .slice(0, LIMIT)
        : [];
    return { values, settled: key !== null && loaded?.request === `${key}:${typed}` };
}
