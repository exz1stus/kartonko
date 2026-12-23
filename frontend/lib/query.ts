import ApiError from "@/lib/api/error";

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

/** Searching for a user that does not exist finds nothing instead of failing. */
export async function emptyForUnknownUser<T>(query: SearchQuery, results: Promise<T[]>): Promise<T[]> {
    try {
        return await results;
    } catch (error) {
        if (query.username && error instanceof ApiError && error.message.includes("record not found")) return [];
        throw error;
    }
}
