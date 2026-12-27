"use client";

import SelectionTray from "@/components/Gallery/SelectionTray";
import useSaveDiscoverItems from "@/hooks/useSaveDiscoverItems";
import { FeedItem } from "@/lib/discover/feed";
import { DISCOVER_SCOPE, selectionId } from "@/lib/discover/selection";

interface Props {
    items: FeedItem[];
    getSrc: (entry: FeedItem) => string;
    onSaved: (entry: FeedItem, imageId: number) => void;
}

/** Uploads the selected items, with common tags and optionally to a board. */
export default function DiscoverTray({ items, getSrc, onSaved }: Props) {
    const save = useSaveDiscoverItems(getSrc, onSaved);
    return <SelectionTray scope={DISCOVER_SCOPE} count={items.length} save={async (tags, onProgress) => {
        const { imageIds, failed } = await save(items, { tags, onProgress });
        return { imageIds, failed: failed.map(({ sourceId, item }) => selectionId(sourceId, item.id)) };
    }} />;
}
