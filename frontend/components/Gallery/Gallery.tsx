"use client";
import React, { useCallback, useEffect, useState } from "react";
import { SearchQuery } from "./ImageSearch";
import { emptyForUnknownUser, isQueryEmpty, isRanked, withoutHidden } from "@/lib/query";
import { SimilarImage } from "@/lib/image/similar";
import Scrollbar from "@/components/template/Scrollbar";
import InfiniteImageGrid from "@/components/Gallery/InfiniteImageGrid";
import { ImageMetadata } from "@/lib/api/generated/model";
import useImageChanges from "@/hooks/useImageChanges";
import useInfiniteScroll from "@/hooks/useInfiniteScroll";
import useRememberedSearch from "@/hooks/useRememberedSearch";
import useRemovals from "@/hooks/useRemovals";
import { getImagesByQuery } from "@/lib/api/generated/client";
import GalleryToolbar from "@/components/Gallery/GalleryToolbar";
import ShowNewButton from "@/components/Gallery/ShowNewButton";
import HiddenSwitch from "@/components/Gallery/HiddenSwitch";
import HiddenMark from "@/components/Gallery/HiddenMark";
import { useTranslations } from "@/contexts/LocaleContext";
import { imagesDeletedEvent } from "@/lib/image/deletedImages";

interface Props {
    initialImages: ImageMetadata[];
    initReachedEnd: boolean;
    initialQuery: SearchQuery;
    initialSimilar?: SimilarImage | "failed";
    /** Whether to show private and unlisted images of the user too. Leave it out to offer no choice. */
    hidden?: boolean;
    /** Shows only images with this tag, whatever the user searches for. */
    tag?: string;
    /** Scroll with the page around it instead of on its own. */
    embedded?: boolean;
}

const Gallery: React.FC<Props> = ({
    initialImages,
    initReachedEnd,
    initialQuery,
    initialSimilar,
    hidden,
    tag,
    embedded = false,
}) => {
    const page = `gallery:${hidden ? "hidden:" : ""}${tag ? `tag:${tag}:` : ""}${JSON.stringify(initialQuery)}`;
    const { search, saveSearch } = useRememberedSearch(page);
    // A link to a search shows that search, whatever it was changed to before.
    const restored = isQueryEmpty(initialQuery) ? search : undefined;
    const { t } = useTranslations();
    const [searchQuery, setSearchQuery] = useState<SearchQuery>(restored?.query ?? initialQuery);

    const fetchImages = useCallback(
        async (
            searchQuery: SearchQuery,
            cursor: number,
            requestSize: number,
        ): Promise<ImageMetadata[]> => {
            return await emptyForUnknownUser(searchQuery, getImagesByQuery({
                ...(hidden ? searchQuery : withoutHidden(searchQuery)),
                tags: tag ? [...new Set([tag, ...(searchQuery.tags ?? [])])] : searchQuery.tags,
                cursor: cursor,
                limit: requestSize,
            }));
        },
        [hidden, tag],
    );

    const { items, loading, reachedEnd, error, retry, removeItems, refreshNewest, newCount, scrollToTop, sentinelRef, gridRef } = useInfiniteScroll<
        SearchQuery,
        ImageMetadata
    >({
        fetchFn: fetchImages,
        query: searchQuery,
        initialItems: restored ? [] : initialImages,
        initialReachedEnd: !restored && initReachedEnd,
        page,
    });

    // The best match comes first in the others, and new images are not compared yet.
    useImageChanges(refreshNewest, !isRanked(searchQuery));

    useEffect(() => {
        const onImagesDeleted = (event: Event) => {
            const deleted = new Set((event as CustomEvent<number[]>).detail);
            if (deleted.size) removeItems((image) => deleted.has(image.id));
        };
        window.addEventListener(imagesDeletedEvent, onImagesDeleted);
        return () => window.removeEventListener(imagesDeletedEvent, onImagesDeleted);
    }, [removeItems]);

    const tags = tag ? [tag, ...(searchQuery.tags ?? [])] : searchQuery.tags;
    const forget = (ids: number[]) => removeItems((image) => ids.includes(image.id));
    useRemovals("home", { tags, onUntagged: forget });

    const grid = (
        <InfiniteImageGrid gridRef={gridRef} selectionScope="home" images={items} loading={loading} reachedEnd={reachedEnd} error={error} retry={retry} sentinelRef={sentinelRef} dropIntent={{ tags }} renderAction={(image) => image.visibility !== "public" && <HiddenMark visibility={image.visibility} />} emptyMessage={t("gallery.noResults")} />
    );

    return (
        <div className={`flex flex-col ${embedded ? "" : "h-full"}`}>
            <GalleryToolbar
                scope="home"
                images={items}
                searching={loading && items.length === 0}
                className={embedded ? "top-0 z-20 sticky bg-background rounded-t-xl" : ""}
                initialQuery={{ ...(restored?.query ?? initialQuery), user_id: initialQuery.user_id }}
                initialSimilar={restored ? restored.similar : initialSimilar}
                onQueryChange={(query, similar) => {
                    setSearchQuery(query);
                    saveSearch(query, similar);
                }}
            >
                {hidden !== undefined && <HiddenSwitch hidden={hidden} />}
            </GalleryToolbar>
            <div className={`z-20 h-0 ${embedded ? "sticky top-16" : "relative"}`}><ShowNewButton count={newCount} onClick={scrollToTop} /></div>
            {embedded ? grid : (
                <Scrollbar className="flex-1 min-h-0 overflow-x-hidden overscroll-contain">
                    {grid}
                </Scrollbar>
            )}
        </div>
    );
};

export default Gallery;
