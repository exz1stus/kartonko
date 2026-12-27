"use client";
import React, { useCallback, useEffect, useState } from "react";
import { SearchQuery, ImageSearch } from "./ImageSearch";
import { emptyForUnknownUser, isQueryEmpty } from "@/lib/query";
import { SimilarImage } from "@/lib/image/similar";
import Scrollbar from "@/components/template/Scrollbar";
import InfiniteImageGrid from "@/components/Gallery/InfiniteImageGrid";
import { ImageMetadata } from "@/lib/api/generated/model";
import useInfiniteScroll from "@/hooks/useInfiniteScroll";
import useRememberedSearch from "@/hooks/useRememberedSearch";
import { ImageIcon } from "lucide-react";
import { getImagesByQuery } from "@/lib/api/generated/client";
import GallerySelectionControls from "@/components/Gallery/GallerySelectionControls";
import LibrarySwitch from "@/components/Gallery/LibrarySwitch";
import SaveSearch from "@/components/Boards/SaveSearch";
import { useTranslations } from "@/contexts/LocaleContext";
import { cn } from "@/lib/utils";
import { imagesDeletedEvent } from "@/lib/image/deletedImages";

interface Props {
    initialImages: ImageMetadata[];
    initReachedEnd: boolean;
    initialQuery: SearchQuery;
    initialSimilar?: SimilarImage | "failed";
    /** Whether to show only images of the user. Leave it out to offer no choice. */
    library?: boolean;
    /** Scroll with the page around it instead of on its own. */
    embedded?: boolean;
}

const Gallery: React.FC<Props> = ({
    initialImages,
    initReachedEnd,
    initialQuery,
    initialSimilar,
    library,
    embedded = false,
}) => {
    const page = `gallery:${library ? "library:" : ""}${JSON.stringify(initialQuery)}`;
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
                ...searchQuery,
                library: library || undefined,
                cursor: cursor,
                limit: requestSize,
            }));
        },
        [library],
    );

    const { items, loading, reachedEnd, error, retry, removeItems, sentinelRef, gridRef } = useInfiniteScroll<
        SearchQuery,
        ImageMetadata
    >({
        fetchFn: fetchImages,
        query: searchQuery,
        initialItems: restored ? [] : initialImages,
        initialReachedEnd: !restored && initReachedEnd,
        page,
    });

    useEffect(() => {
        const onImagesDeleted = (event: Event) => {
            const deleted = new Set((event as CustomEvent<number[]>).detail);
            if (deleted.size) removeItems((image) => deleted.has(image.id));
        };
        window.addEventListener(imagesDeletedEvent, onImagesDeleted);
        return () => window.removeEventListener(imagesDeletedEvent, onImagesDeleted);
    }, [removeItems]);

    const footer = (
        <div className="flex gap-3 px-5">
            <ImageIcon />
            Images: {items.length}
        </div>
    );

    const grid = (
        <>
            <InfiniteImageGrid gridRef={gridRef} images={items} loading={loading} reachedEnd={reachedEnd} error={error} retry={retry} sentinelRef={sentinelRef} dropIntent={{ tags: searchQuery.tags }} emptyMessage={library && isQueryEmpty(searchQuery) ? t("library.empty") : t("gallery.noResults")} />
            {reachedEnd && footer}
        </>
    );

    return (
        <div className={cn("flex flex-col", !embedded && "h-full")}>
            <div className={cn("flex shrink-0 flex-wrap items-center border-b border-surface-20", embedded && "top-0 z-20 sticky bg-background rounded-t-xl")}>
                {library !== undefined && <LibrarySwitch library={library} />}
                <ImageSearch
                    initialQuery={{ ...(restored?.query ?? initialQuery), user_id: initialQuery.user_id }}
                    initialSimilar={restored ? restored.similar : initialSimilar}
                    onQueryChange={(query, similar) => {
                        setSearchQuery(query);
                        saveSearch(query, similar);
                    }}
                    className="min-w-60 flex-1 p-4"
                />
                {!embedded && <SaveSearch query={searchQuery} />}
                <GallerySelectionControls scope="home" images={items} />
            </div>
            {embedded ? grid : (
                <Scrollbar className="flex-1 min-h-0 overflow-x-hidden overscroll-contain">
                    {grid}
                </Scrollbar>
            )}
        </div>
    );
};

export default Gallery;
