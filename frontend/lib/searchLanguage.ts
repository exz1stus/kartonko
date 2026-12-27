import type { SearchQuery } from "@/lib/query";
import { normalizeResolution } from "@/lib/resolution";
import { sanitizeName } from "@/lib/sanitizeName";

// Search language: plain text matches names, tags and image content, and
// filters narrow it down. A filter is `key:value`, combined with `!`, `&`, `|`
// and parentheses:
//
//   !user:alice                  not uploaded by alice
//   tag:cat|dog&funny            cat, or both dog and funny
//   (tag:cat | user:bob)         operators work across keys
//
// A key applies to all values up to the next key, `&` binds tighter than `|`,
// and separate filters all have to match. Between tags a comma means `&`.
// Values with spaces or operators are quoted. Everything else is plain text.
// The backend reads the same language in backend/internal/image/filter.go.
export const filterKeys = ["prefix", "tag", "user", "board", "format", "resolution", "semantic", "source", "visibility"] as const;
export type FilterKey = (typeof filterKeys)[number];

/** Filters that have no query parameter of their own. */
const expressionKeys: readonly FilterKey[] = ["board", "format", "resolution", "source", "visibility"];
/** Filters with one value per image, where a new value replaces the old one. */
const singleKeys: readonly FilterKey[] = ["prefix", "user", "format", "visibility"];

export interface Term {
    key: FilterKey;
    value: string;
}

export type Filter = Term | { not: Filter } | { all: Filter[] } | { any: Filter[] };

export interface Draft {
    value: string;
    caret: number;
}

interface TermRange extends Term {
    start: number;
    end: number;
}

interface Token {
    /** Missing while nothing complete was typed. */
    filter?: Filter;
    /** Every value in the token, including empty ones. */
    terms: TermRange[];
    start: number;
    end: number;
    /** A parenthesis or a value is still missing. */
    unfinished: boolean;
}

const keyPattern = `(${filterKeys.join("|")}):`;
const startsFilter = new RegExp(`^(?:[!(]\\s*)*${keyPattern}`, "i");
const startsKey = new RegExp(`^${keyPattern}`, "i");

function normalizeValue(key: FilterKey, raw: string): string {
    const quoted = raw.startsWith('"');
    const value = raw.replace(/^"/, "").replace(/"$/, "");
    switch (key) {
        case "prefix":
        case "tag":
            return sanitizeName(value.trim());
        case "board":
            // Same as the address of a board, so that its name works too.
            return value.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, "-").replace(/^-|-$/g, "");
        case "format":
            return value.trim().toLowerCase().replace(/^\./, "").replace(/^jpeg$/, "jpg");
        case "resolution":
            return normalizeResolution(value);
        case "semantic":
            return (quoted ? value : value.replace(/_/g, " ")).trim();
        case "visibility":
            return value.trim().toLowerCase();
        case "user":
        case "source":
            return value.trim();
    }
}

function combine(kind: "all" | "any", filters: (Filter | undefined)[]): Filter | undefined {
    const present = filters.filter((filter) => filter !== undefined);
    if (present.length < 2) return present[0];
    return kind === "all" ? { all: present } : { any: present };
}

const negate = (filter?: Filter): Filter | undefined =>
    filter && ("not" in filter ? filter.not : { not: filter });

/** Reads one filter. Unfinished input is fine: missing parts are left out. */
class FilterReader {
    terms: TermRange[] = [];
    unfinished = false;

    constructor(private input: string, public pos: number) {}

    private rest() {
        return this.input.slice(this.pos);
    }

    private accept(operators: string): boolean {
        const [match] = new RegExp(`^\\s*[${operators}]\\s*`).exec(this.rest()) ?? [""];
        this.pos += match.length;
        return match !== "";
    }

    private combination(and: string, operand: () => Filter | undefined, more: () => boolean): Filter | undefined {
        const any: (Filter | undefined)[] = [];
        let all: (Filter | undefined)[] = [];
        for (;;) {
            all.push(operand());
            const start = this.pos;
            if (this.accept(and) && more()) continue;
            this.pos = start;
            any.push(combine("all", all));
            all = [];
            if (this.accept("|") && more()) continue;
            this.pos = start;
            return combine("any", any);
        }
    }

    filter(): Filter | undefined {
        return this.combination("&", () => this.operand(), () => startsFilter.test(this.rest()));
    }

    private close() {
        // Not `accept`: a space after the parenthesis starts something new.
        const closing = /^\s*\)/.exec(this.rest());
        if (closing) {
            this.pos += closing[0].length;
            return;
        }
        this.unfinished = true;
        // The next key may be half typed: `(tag:cat us`.
        this.pos += /^\s*[!(]*[a-z]*$/i.exec(this.rest())?.[0].length ?? 0;
    }

    private operand(): Filter | undefined {
        if (this.accept("!")) return negate(this.operand());
        if (this.accept("(")) {
            const filters: (Filter | undefined)[] = [];
            while (startsFilter.test(this.rest().trimStart())) {
                this.pos += this.rest().length - this.rest().trimStart().length;
                filters.push(this.filter());
            }
            this.close();
            return combine("all", filters);
        }
        const match = startsKey.exec(this.rest());
        if (!match) return undefined;
        this.pos += match[0].length;
        return this.values(match[1].toLowerCase() as FilterKey);
    }

    private values(key: FilterKey): Filter | undefined {
        return this.combination(key === "tag" ? "&," : "&", () => this.value(key), () => !startsFilter.test(this.rest()));
    }

    private value(key: FilterKey): Filter | undefined {
        if (this.rest().startsWith("!")) {
            this.pos++;
            return negate(this.value(key));
        }
        if (this.rest().startsWith("(")) {
            this.pos++;
            const filter = this.values(key);
            this.close();
            return filter;
        }
        const pattern = key === "tag" ? /^(?:"[^"]*"?|[^\s|&()",]*)/ : /^(?:"[^"]*"?|[^\s|&()"]*)/;
        const [raw] = pattern.exec(this.rest())!;
        const start = this.pos;
        this.pos += raw.length;
        const value = normalizeValue(key, raw);
        this.terms.push({ key, value, start, end: this.pos });
        this.unfinished = raw === "" || (raw.startsWith('"') && !/^".*"$/.test(raw)) || this.unfinished;
        return value ? { key, value } : undefined;
    }
}

function findTokens(input: string): Token[] {
    const tokens: Token[] = [];
    for (let pos = 0; pos < input.length; pos++) {
        if ((pos > 0 && !/\s/.test(input[pos - 1])) || !startsFilter.test(input.slice(pos))) continue;
        const reader = new FilterReader(input, pos);
        const filter = reader.filter();
        tokens.push({ filter, terms: reader.terms, start: pos, end: reader.pos, unfinished: reader.unfinished });
        pos = reader.pos;
    }
    return tokens;
}

const isTerm = (filter: Filter): filter is Term => "key" in filter;

/** The key shared by every value of a filter. */
function commonKey(filter: Filter): FilterKey | undefined {
    if (isTerm(filter)) return filter.key;
    if ("not" in filter) return commonKey(filter.not);
    const keys = ("all" in filter ? filter.all : filter.any).map(commonKey);
    return keys.every((key) => key === keys[0]) ? keys[0] : undefined;
}

function formatValue({ key, value }: Term): string {
    const quoted = /[\s|&()]|^!/.test(value) || (key === "tag" && value.includes(",")) || (key === "semantic" && value.includes("_"));
    return quoted ? `"${value}"` : value;
}

/** Writes a filter the way it is typed; `key` is one already written before it. */
export function formatFilter(filter: Filter, key?: FilterKey): string {
    const shared = commonKey(filter);
    if (shared && !key) {
        // `!tag:cat` rather than `tag:!cat`.
        return "not" in filter
            ? `!${formatFilter(filter.not)}`
            : `${shared}:${formatFilter(filter, shared)}`;
    }
    if (isTerm(filter)) return formatValue(filter);
    const nested = (inner: Filter) => (isTerm(inner) || "not" in inner ? formatFilter(inner, key) : `(${formatFilter(inner, key)})`);
    if ("not" in filter) return `!${nested(filter.not)}`;
    if ("any" in filter) return filter.any.map((inner) => ("all" in inner ? formatFilter(inner, key) : nested(inner))).join("|");
    return filter.all.map(nested).join("&");
}

/** Splits a filter for display into its label and the rest. */
export function filterLabel(filter: Filter): { label: string; value: string } {
    const text = formatFilter(filter);
    const label = commonKey(filter) ? /^!?[a-z]+:/.exec(text)![0] : "";
    return { label, value: text.slice(label.length).replace(/^"([^"]*)"$/, "$1") };
}

/** Filters add up, but a new plain prefix, user or format replaces the old one. */
export function addFilter(filters: Filter[], filter: Filter): Filter[] {
    if (filters.some((current) => formatFilter(current) === formatFilter(filter))) return filters;
    const replaces = isTerm(filter) && singleKeys.includes(filter.key);
    return [...(replaces ? filters.filter((current) => !isTerm(current) || current.key !== filter.key) : filters), filter];
}

/** The filter the caret is in or right after, which is still being typed. */
function activeToken({ value, caret }: Draft): Token | undefined {
    return findTokens(value).find(({ terms, start, end }) => caret > start && caret <= end && caret >= (terms[0]?.start ?? end));
}

/** The value the caret is in or right after. */
export function activeTerm(draft: Draft): Term | undefined {
    const { caret } = draft;
    const term = activeToken(draft)?.terms.findLast(({ start, end }) => caret >= start && caret <= end);
    return term && { key: term.key, value: term.value };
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

function extract(draft: Draft, tokens: Token[]): { filters: Filter[]; draft: Draft } {
    return {
        filters: tokens.map(({ filter }) => filter).filter((filter) => filter !== undefined),
        draft: tokens.reduceRight((current, { start, end }) => removeRange(current, start, end), draft),
    };
}

/**
 * Moves finished filters out of the draft. The one at the caret is left alone
 * unless `all` is set.
 */
export function extractFilters(draft: Draft, all = false): { filters: Filter[]; draft: Draft } {
    const active = all ? undefined : activeToken(draft);
    return extract(draft, findTokens(draft.value).filter(
        ({ start, terms }) => start !== active?.start && terms.some(({ start, end }) => end > start),
    ));
}

/** Replaces the value at the caret, and finishes the filter if it is complete. */
export function completeTerm(draft: Draft, value: string): { filters: Filter[]; draft: Draft } {
    const term = activeToken(draft)?.terms.findLast(({ start, end }) => draft.caret >= start && draft.caret <= end);
    if (!term) return { filters: [], draft };
    const before = draft.value.slice(0, term.start) + formatValue({ key: term.key, value });
    const completed = { value: before + draft.value.slice(term.end), caret: before.length };
    const token = activeToken(completed);
    return token && !token.unfinished ? extract(completed, [token]) : { filters: [], draft: completed };
}

/** The word being typed as the name of a filter, after any `!` and `(`. */
const keyWord = /(^|\s)([!(]*)([a-z]*)$/i;

/** Filter names matching the word being typed; all of them in an empty bar. */
export function suggestKeys({ value, caret }: Draft): FilterKey[] {
    if (value.trim() === "") return [...filterKeys];
    if (/^\S/.test(value.slice(caret))) return [];
    const [, , operators, word] = keyWord.exec(value.slice(0, caret)) ?? [];
    return operators || word ? filterKeys.filter((key) => key.startsWith(word.toLowerCase())) : [];
}

/** Replaces the word at the caret with `key:`. */
export function insertKey({ value, caret }: Draft, key: FilterKey): Draft {
    const before = value.slice(0, caret).replace(keyWord, "$1$2") + `${key}:`;
    return { value: before + value.slice(caret), caret: before.length };
}

/** Whether typing `operator` in an empty bar goes on with the last filter. */
export function continuesFilter(filter: Filter | undefined, operator: string): boolean {
    if (!filter) return false;
    return operator === "|" || operator === "&" || (operator === "," && commonKey(filter) === "tag");
}

export function toQuery(filters: Filter[], draft: Draft): SearchQuery {
    // An unfinished prefix already narrows the results; other unfinished
    // filters would only match by accident.
    const active = activeToken(draft);
    const live = active?.filter && active.terms.every(({ key }) => key === "prefix") ? [active.filter] : [];
    const applied = live.reduce(addFilter, filters);

    const rest = findTokens(draft.value).reduceRight((current, { start, end }) => removeRange(current, start, end), draft);
    const values = (key: FilterKey) => applied.filter(isTerm).filter((term) => term.key === key).map((term) => term.value);

    const query: SearchQuery = {};
    const [prefix] = values("prefix");
    const text = rest.value.trim();
    const semantic = values("semantic").join(" ");
    const tags = values("tag");
    const [username] = values("user");
    const filter = applied.filter((current) => !isTerm(current) || expressionKeys.includes(current.key)).map((current) => formatFilter(current)).join(" ");
    if (prefix) query.prefix = prefix;
    if (text) query.text = text;
    if (semantic) query.semantic = semantic;
    if (tags.length) query.tags = tags;
    if (username) query.username = username;
    if (filter) query.filter = filter;
    return query;
}

export function fromQuery(query: SearchQuery): { filters: Filter[]; draft: Draft } {
    const filters: Filter[] = [];
    if (query.prefix) filters.push({ key: "prefix", value: query.prefix });
    for (const value of query.tags ?? []) filters.push({ key: "tag", value });
    if (query.username) filters.push({ key: "user", value: query.username });
    if (query.semantic) filters.push({ key: "semantic", value: query.semantic });
    if (query.filter) filters.push(...extractFilters({ value: query.filter, caret: 0 }, true).filters);
    const value = query.text ?? "";
    return { filters, draft: { value, caret: value.length } };
}

/** Writes a search the way it is typed. */
export function describeQuery(query: SearchQuery): string {
    const { filters, draft } = fromQuery(query);
    return [...filters.map((filter) => formatFilter(filter)), draft.value].filter(Boolean).join(" ");
}
