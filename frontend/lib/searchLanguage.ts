import type { SearchQuery } from "@/lib/query";
import { sanitizeName } from "@/lib/sanitizeName";

// Search language: plain text is a semantic query, `key:value` is a filter.
// Values with spaces are quoted. Unknown keys stay plain text.
export const filterKeys = ["prefix", "tag", "user", "semantic"] as const;
export type FilterKey = (typeof filterKeys)[number];

export interface Filter {
    key: FilterKey;
    value: string;
}

export interface Draft {
    value: string;
    caret: number;
}

interface Token {
    key: FilterKey;
    /** Value as typed, including quotes. */
    raw: string;
    start: number;
    end: number;
}

function findTokens(input: string): Token[] {
    const pattern = /(^|\s)(prefix|tag|user|semantic):("[^"]*(?:"(?=\s|$)|$)|[^\s"]*(?=\s|$))/gi;
    return [...input.matchAll(pattern)].map((match) => ({
        key: match[2].toLowerCase() as FilterKey,
        raw: match[3],
        start: match.index + match[1].length,
        end: match.index + match[0].length,
    }));
}

function unquote(raw: string) {
    return raw.replace(/^"/, "").replace(/"$/, "");
}

function normalizeValue(key: FilterKey, raw: string): string {
    const value = unquote(raw);
    switch (key) {
        case "prefix":
        case "tag":
            return sanitizeName(value.trim());
        case "semantic":
            return (raw.startsWith('"') ? value : value.replace(/_/g, " ")).trim();
        case "user":
            return value.trim();
    }
}

export function formatFilter({ key, value }: Filter): string {
    const quoted = /\s/.test(value) || (key === "semantic" && value.includes("_"));
    return `${key}:${quoted ? `"${value}"` : value}`;
}

/** Tags and semantic filters add up; a new prefix or user replaces the old one. */
export function addFilter(filters: Filter[], filter: Filter): Filter[] {
    if (filters.some((f) => f.key === filter.key && f.value === filter.value)) return filters;
    const repeatable = filter.key === "tag" || filter.key === "semantic";
    return [...(repeatable ? filters : filters.filter((f) => f.key !== filter.key)), filter];
}

/** The filter the caret is in or right after, which is still being typed. */
export function activeToken({ value, caret }: Draft): Token | undefined {
    return findTokens(value).find((token) => token.start <= caret && caret <= token.end);
}

function removeRange({ value, caret }: Draft, start: number, end: number): Draft {
    const before = value.slice(0, start);
    let after = value.slice(end);
    // One of the spaces around the filter goes with it.
    if ((before === "" || /\s$/.test(before)) && /^\s/.test(after)) after = after.slice(1);
    const removed = value.length - before.length - after.length;
    return {
        value: before + after,
        caret: caret <= start ? caret : Math.max(start, caret - removed),
    };
}

/**
 * Moves finished filters out of the draft. The one at the caret is left alone
 * unless `all` is set.
 */
export function extractFilters(draft: Draft, all = false): { filters: Filter[]; draft: Draft } {
    const active = all ? undefined : activeToken(draft);
    const tokens = findTokens(draft.value).filter(
        (token) => token.start !== active?.start && unquote(token.raw).trim() !== "",
    );
    const filters = tokens
        .map(({ key, raw }) => ({ key, value: normalizeValue(key, raw) }))
        .filter((filter) => filter.value !== "");
    const rest = tokens.reduceRight((current, { start, end }) => removeRange(current, start, end), draft);
    return { filters, draft: rest };
}

export function removeActiveToken(draft: Draft): Draft {
    const active = activeToken(draft);
    return active ? removeRange(draft, active.start, active.end) : draft;
}

/** Filter names matching the word being typed; all of them in an empty bar. */
export function suggestKeys({ value, caret }: Draft): FilterKey[] {
    if (value.trim() === "") return [...filterKeys];
    if (/^\S/.test(value.slice(caret))) return [];
    const word = /(?:^|\s)([a-z]+)$/i.exec(value.slice(0, caret))?.[1].toLowerCase();
    return word ? filterKeys.filter((key) => key.startsWith(word)) : [];
}

/** Replaces the word at the caret with `key:`. */
export function insertKey({ value, caret }: Draft, key: FilterKey): Draft {
    const before = value.slice(0, caret).replace(/\S*$/, "") + `${key}:`;
    return { value: before + value.slice(caret), caret: before.length };
}

export function toQuery(filters: Filter[], draft: Draft): SearchQuery {
    const active = activeToken(draft);
    // An unfinished prefix already narrows the results; other unfinished
    // filters would only match by accident.
    const typedPrefix = active?.key === "prefix" ? normalizeValue("prefix", active.raw) : "";
    const last = (key: FilterKey) => filters.findLast((filter) => filter.key === key)?.value;
    const values = (key: FilterKey) => filters.filter((filter) => filter.key === key).map((filter) => filter.value);

    let rest = draft;
    for (const token of findTokens(draft.value).reverse()) rest = removeRange(rest, token.start, token.end);

    const query: SearchQuery = {};
    const prefix = typedPrefix || last("prefix");
    const text = [...values("semantic"), rest.value.trim()].filter(Boolean).join(" ");
    const tags = values("tag");
    const username = last("user");
    if (prefix) query.prefix = prefix;
    if (text) query.text = text;
    if (tags.length) query.tags = tags;
    if (username) query.username = username;
    return query;
}

export function fromQuery(query: SearchQuery): { filters: Filter[]; draft: Draft } {
    const filters: Filter[] = [];
    if (query.prefix) filters.push({ key: "prefix", value: query.prefix });
    for (const value of query.tags ?? []) filters.push({ key: "tag", value });
    if (query.username) filters.push({ key: "user", value: query.username });
    const value = query.text ?? "";
    return { filters, draft: { value, caret: value.length } };
}
