"use client";

import { useState } from "react";
import { recall, remember } from "@/lib/gallery/memory";
import { SimilarImage } from "@/lib/image/similar";
import { isQueryEmpty, SearchQuery } from "@/lib/query";

export interface RememberedSearch {
    query: SearchQuery;
    similar?: SimilarImage;
}

/** The search that a page was left with, if it had one. */
export default function useRememberedSearch(page: string) {
    const key = `search:${page}`;
    const [search] = useState(() => recall<RememberedSearch>(key));
    const saveSearch = (query: SearchQuery, similar?: SimilarImage) =>
        remember(key, isQueryEmpty(query) ? null : { query, similar });
    return { search, saveSearch };
}
