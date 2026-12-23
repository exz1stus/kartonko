import ApiError from "@/lib/api/error";

export interface SearchQuery {
    /** Filename prefix. */
    prefix?: string;
    /** Natural-language semantic query. */
    text?: string;
    tags?: string[];
    username?: string;
    user_id?: number;
}

export function isQueryEmpty(query: SearchQuery) {
    return !query.prefix && !query.text && !query.tags?.length && !query.username;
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
