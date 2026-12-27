import ApiError from "@/lib/api/error";
import type { BoardSearch } from "@/lib/api/generated/model";

export interface SearchQuery {
    /** Filename prefix. */
    prefix?: string;
    /** Matches names, tags and image content. */
    text?: string;
    /** Matches image content only. */
    semantic?: string;
    tags?: string[];
    /** Vector of an image to compare with, see lib/image/similar.ts. */
    similar?: string;
    /** Filters with operators, see lib/searchLanguage.ts. */
    filter?: string;
    username?: string;
    user_id?: number;
}

export function isQueryEmpty(query: SearchQuery) {
    return !query.prefix && !query.text && !query.semantic && !query.similar && !query.filter && !query.tags?.length && !query.username;
}

/** Leaves out what only the user can find, unless they search for it. */
export const withoutHidden = <T extends SearchQuery>(query: T): T =>
    /\bvisibility:/.test(query.filter ?? "") ? query : { ...query, filter: query.filter ? `(${query.filter}) visibility:public` : "visibility:public" };

/** Whether the best match comes first instead of the newest image. */
export const isRanked = ({ text, semantic, similar, filter }: SearchQuery) =>
    !!(text || semantic || similar || filter?.includes("semantic:"));

/** The part of a search that a smart board can keep. */
export const boardSearchOf = ({ prefix, text, semantic, tags, username, filter }: SearchQuery): BoardSearch =>
    ({ prefix, text, semantic, tags, username, filter });

/** Searching for a user that does not exist finds nothing instead of failing. */
export async function emptyForUnknownUser<T>(query: SearchQuery, results: Promise<T[]>): Promise<T[]> {
    try {
        return await results;
    } catch (error) {
        if (query.username && error instanceof ApiError && error.message.includes("record not found")) return [];
        throw error;
    }
}
