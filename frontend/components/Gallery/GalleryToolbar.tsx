"use client";

import { ReactNode } from "react";
import { SearchQuery } from "@/lib/query";
import { SimilarImage } from "@/lib/image/similar";
import GallerySelectionControls from "./GallerySelectionControls";
import { ImageSearch } from "./ImageSearch";

interface Props {
    scope: string;
    images: { id: number; user_id: number }[];
    initialQuery?: SearchQuery;
    initialSimilar?: SimilarImage | "failed";
    onQueryChange: (query: SearchQuery, similar?: SimilarImage) => void;
    /** The first results are being loaded. */
    searching?: boolean;
    /** Before the search. */
    children?: ReactNode;
    className?: string;
}

/** Search and selection, the same above every gallery of uploaded images. */
export default function GalleryToolbar({ scope, images, initialQuery, initialSimilar, onQueryChange, searching, children, className = "" }: Props) {
    return (
        <div className={`flex flex-wrap items-center border-surface-20 border-b shrink-0 ${className}`}>
            {children}
            <ImageSearch initialQuery={initialQuery} initialSimilar={initialSimilar} onQueryChange={onQueryChange} searching={searching} className="flex-1 px-4 py-3 min-w-44" />
            <GallerySelectionControls scope={scope} images={images} />
        </div>
    );
}
