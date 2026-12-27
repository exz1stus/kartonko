"use client";

import { MouseEvent, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { ArrowUp } from "lucide-react";
import { useInView } from "react-intersection-observer";
import { toast } from "sonner";
import GalleryImageGrid from "@/components/Gallery/GalleryImageGrid";
import GallerySelectionControls from "@/components/Gallery/GallerySelectionControls";
import Scrollbar from "@/components/template/Scrollbar";
import { useTranslations } from "@/contexts/LocaleContext";
import useDiscoverFeed from "@/hooks/useDiscoverFeed";
import useGalleryPlace, { Anchor, GALLERY_TOP_PX } from "@/hooks/useGalleryPlace";
import { getGallerySelectionState, useGallerySelection } from "@/hooks/useGallerySelection";
import usePreUpload from "@/hooks/usePreUpload";
import useSaveDiscoverItems from "@/hooks/useSaveDiscoverItems";
import useUploadedItems from "@/hooks/useUploadedItems";
import { getGetDiscoverItemThumbnailUrl, getGetRawDiscoverItemUrl } from "@/lib/api/generated/client";
import { DiscoverItem, DiscoverSource, ImageMetadata } from "@/lib/api/generated/model";
import { Feed, FeedItem } from "@/lib/discover/feed";
import { DISCOVER_SCOPE, selectionId } from "@/lib/discover/selection";
import { markShift } from "@/lib/discover/shiftHint";
import { setFileOrigin } from "@/lib/image/fileOrigins";
import { recall, remember } from "@/lib/gallery/memory";
import DiscoverPreview from "./DiscoverPreview";
import DiscoverTray from "./DiscoverTray";
import SourceIcon from "./SourceIcon";
import UploadedLink from "./UploadedLink";

/** How often to check which older items are on screen and need a refresh. */
const VISIBLE_CHECK_MS = 5000;

/** Where a feed was left. */
interface Place {
    feeds: Map<number, Feed>;
    heldAfter: string | null;
    anchors: Anchor[];
}

const numberOf = ({ sourceId, item }: FeedItem) => selectionId(sourceId, item.id);
/**
 * What an upload is called, which others see. Refs of personal chats have IDs of
 * the account, and their titles can be names of people. A feed with a query may be
 * a private one.
 */
const fileName = ({ provider, ref, title }: DiscoverSource) =>
    provider === "telegram_channel" ? ref
        : provider === "telegram_group" ? title
        : provider === "rss" ? /[?@]/.test(ref) ? "web" : title
        : "telegram";
/** Items of feeds have a long hash as ID. */
const itemName = ({ item }: FeedItem) => item.id.length < 32 ? item.id : item.id.slice(0, 12);

const thumbnailUrl = ({ sourceId, item }: FeedItem) => `/api${getGetDiscoverItemThumbnailUrl(sourceId, item.id)}?v=${item.version}`;
const rawUrl = ({ sourceId, item }: FeedItem) => `/api${getGetRawDiscoverItemUrl(sourceId, item.id)}?v=${item.version}`;

/** Images of the sources in one list. Needs a new key when the sources change. */
export default function DiscoverFeed({ sources }: { sources: DiscoverSource[] }) {
    const { t } = useTranslations();
    const place = `place:discover:${sources.map((source) => source.id).join()}`;
    const [saved] = useState(() => recall<Place>(place));
    const { anchors, gridRef } = useGalleryPlace(saved?.anchors);
    const { feeds, items: all, hasOlder, loaded, delayed, loadingOlder, error, paused, loadOlder, refreshItems, setSaved } =
        useDiscoverFeed(sources.map((source) => source.id), saved?.feeds);
    const queueUpload = usePreUpload();
    const saveNow = useSaveDiscoverItems(thumbnailUrl, setSaved);
    const savingNow = useRef(new Set<number>());
    const scrollRef = useRef<HTMLDivElement>(null);
    // Newer items wait while the user is scrolled down, so that nothing moves.
    const [heldAfter, setHeldAfter] = useState<string | null>(saved?.heldAfter ?? null);
    const [previewId, setPreviewId] = useState<number | null>(null);
    const selectedIds = useGallerySelection(DISCOVER_SCOPE, (state) => state.selectedIds);
    const { ref: sentinelRef, inView } = useInView({ rootMargin: "400px" });

    const items = useMemo(() => heldAfter === null
        ? all
        : all.filter(({ item }) => new Date(item.posted_at) <= new Date(heldAfter)), [all, heldAfter]);
    const byNumber = useMemo(() => new Map(all.map((entry) => [numberOf(entry), entry])), [all]);
    const { uploadedAs, onImageLoad } = useUploadedItems(scrollRef, byNumber);
    // The same object for the same item, or the grid draws all of them again.
    const [cards] = useState(() => new WeakMap<DiscoverItem, ImageMetadata>());
    const toImage = (entry: FeedItem): ImageMetadata => ({
        id: numberOf(entry),
        width: entry.item.width,
        height: entry.item.height,
        filename: "",
        hash: "",
        tags: [],
        format: "",
        user_id: 0,
        uploaded_at: entry.item.posted_at,
        embedding_status: "",
        visibility: "public",
    });
    const images = useMemo(() => items.map((entry) => {
        const image = cards.get(entry.item) ?? toImage(entry);
        cards.set(entry.item, image);
        return image;
    }), [items, cards]);
    const sourceOf = (entry: FeedItem) => sources.find(({ id }) => id === entry.sourceId)!;

    const selected = selectedIds.flatMap((id) => byNumber.get(id) ?? []);
    const preview = previewId === null ? undefined : byNumber.get(previewId);

    const savePlace = useRef(() => {});
    useLayoutEffect(() => {
        savePlace.current = () => remember<Place>(place, anchors.current.length ? { feeds, heldAfter, anchors: anchors.current } : null);
    });
    useLayoutEffect(() => () => savePlace.current(), []);

    useEffect(() => {
        if (inView && hasOlder && !loadingOlder && !error && !paused) void loadOlder();
    }, [inView, hasOlder, loadingOlder, error, paused, loadOlder]);

    // Forget selected items that were deleted from the source.
    useEffect(() => {
        if (!loaded) return;
        const { selectedIds, selectMany } = getGallerySelectionState(DISCOVER_SCOPE);
        const present = selectedIds.filter((id) => byNumber.has(id));
        if (present.length === selectedIds.length) return;
        selectMany(present);
        toast.message(t("discover.deleted", { count: selectedIds.length - present.length }));
    }, [loaded, byNumber, t]);

    useEffect(() => {
        const timer = setInterval(() => {
            const view = scrollRef.current?.getBoundingClientRect();
            if (!view) return;
            const visible = [...scrollRef.current!.querySelectorAll<HTMLElement>("[data-gallery-image-id]")].filter((card) => {
                const rect = card.getBoundingClientRect();
                return rect.bottom > view.top && rect.top < view.bottom;
            });
            void refreshItems(visible.flatMap((card) => byNumber.get(Number(card.dataset.galleryImageId)) ?? []));
        }, VISIBLE_CHECK_MS);
        return () => clearInterval(timer);
    }, [byNumber, refreshItems]);

    useEffect(() => {
        const element = scrollRef.current;
        if (!element) return;
        const onScroll = () => {
            if (element.scrollTop <= GALLERY_TOP_PX) setHeldAfter(null);
            else setHeldAfter((current) => current ?? all[0]?.item.posted_at ?? null);
        };
        element.addEventListener("scroll", onScroll, { passive: true });
        return () => element.removeEventListener("scroll", onScroll);
    }, [all]);

    const addToUpload = async (entries: FeedItem[]) => {
        try {
            const files = await Promise.all(entries.map(async (entry) => {
                const response = await fetch(rawUrl(entry));
                if (!response.ok) throw new Error(t("discover.failed", { count: 1, error: response.statusText || response.status }));
                const blob = await response.blob();
                const extension = blob.type.replace("image/", "").replace("jpeg", "jpg");
                const file = new File([blob], `${fileName(sourceOf(entry))}_${itemName(entry)}.${extension}`, {
                    type: blob.type,
                    // The upload queue recognises files that it already has by this.
                    lastModified: new Date(entry.item.posted_at).getTime(),
                });
                setFileOrigin(file, { sourceId: entry.sourceId, itemId: entry.item.id, secret: sourceOf(entry).private });
                return file;
            }));
            await queueUpload(files, { background: true });
        } catch (cause) {
            toast.error(cause instanceof Error ? cause.message : String(cause));
        }
    };

    /** The image under the pointer, or the whole selection if it is part of it. */
    const entriesAt = (event: MouseEvent) => {
        const card = (event.target as HTMLElement).closest<HTMLElement>("[data-gallery-image-id]");
        const entry = card && byNumber.get(Number(card.dataset.galleryImageId));
        return !entry ? [] : selected.includes(entry) ? selected : [entry];
    };

    const onContextMenu = (event: MouseEvent) => {
        const entries = entriesAt(event);
        if (entries.length === 0) return;
        event.preventDefault();
        // With Shift and the mouse, onMouseDown has saved them. Shift+F10 is the menu key.
        if (!event.shiftKey || event.button !== 2) void addToUpload(entries);
    };

    /** Shift+right-click uploads at once. Not in onContextMenu, which Firefox leaves out with Shift. */
    const onMouseDown = async (event: MouseEvent) => {
        if (event.button !== 2 || !event.shiftKey) return;
        const entries = entriesAt(event).filter((entry) => !savingNow.current.has(numberOf(entry)));
        if (entries.length === 0) return;
        const numbers = entries.map(numberOf);
        numbers.forEach((number) => savingNow.current.add(number));
        const show = (done: number) => t("discover.saving", { done, total: entries.length });
        const toastId = toast.loading(show(0));
        const { failed } = await saveNow(entries, { onProgress: (done) => { toast.loading(show(done), { id: toastId }); } });
        toast.dismiss(toastId);
        numbers.forEach((number) => savingNow.current.delete(number));
        // What was saved is done. The rest stays selected, to try again.
        const { selectedIds, selectMany } = getGallerySelectionState(DISCOVER_SCOPE);
        const done = new Set(numbers.filter((number) => !failed.some((entry) => numberOf(entry) === number)));
        if (selectedIds.some((id) => done.has(id))) selectMany(selectedIds.filter((id) => !done.has(id)));
    };

    const newCount = all.length - items.length;
    return (
        <div className="relative flex flex-col flex-1 min-h-0">
            <div className="flex justify-between items-center py-1 pl-4 border-surface-20 border-b min-h-10 shrink-0">
                <p role="status" className={`min-w-0 truncate text-sm ${delayed.size > 0 ? "text-amber-600" : "text-muted-foreground"}`}>
                    {delayed.size > 0
                        ? t("discover.delayed", { names: sources.filter(({ id }) => delayed.has(id)).map(({ title }) => title).join(", ") })
                        : <span className="pointer-coarse:hidden">{t("discover.hint")}</span>}
                </p>
                <GallerySelectionControls scope={DISCOVER_SCOPE} images={images} />
            </div>
            {newCount > 0 && (
                <button
                    type="button"
                    onClick={() => scrollRef.current?.scrollTo({ top: 0, behavior: "smooth" })}
                    className="top-16 left-1/2 z-30 absolute inline-flex items-center gap-1 bg-surface-0 hover:bg-surface-20 shadow-lg px-4 py-2 border border-surface-30 transition-colors cursor-pointer rounded-full text-sm -translate-x-1/2"
                >
                    <ArrowUp size={16} />{t("discover.showNew", { count: newCount })}
                </button>
            )}
            <Scrollbar ref={scrollRef} className="min-h-0 overflow-x-hidden overscroll-contain">
                <div ref={markShift} onContextMenu={onContextMenu} onMouseDown={(event) => void onMouseDown(event)} onLoadCapture={onImageLoad}><GalleryImageGrid
                    gridRef={gridRef}
                    images={images}
                    selectionScope={DISCOVER_SCOPE}
                    getExternalSrc={(image) => thumbnailUrl(byNumber.get(image.id)!)}
                    onImageClick={(image) => setPreviewId(image.id)}
                    renderAction={(image) => {
                        const entry = byNumber.get(image.id)!;
                        const imageId = entry.item.image_id ?? uploadedAs(entry);
                        if (!imageId && sources.length === 1) return null;
                        return <div className="flex items-center gap-1">
                            {imageId && <UploadedLink imageId={imageId} certain={!!entry.item.image_id} />}
                            {sources.length > 1 && <span title={sourceOf(entry).title}><SourceIcon source={sourceOf(entry)} className="size-8 shadow-md" /></span>}
                        </div>;
                    }}
                /></div>
                {/* One row that is always there, so that nothing moves when its text changes. */}
                <div role={error ? "alert" : "status"} className="flex justify-center items-center px-4 h-16 text-muted-foreground text-center">
                    {error ? <p className="text-red-500 truncate">{error} <button onClick={() => void loadOlder()} className="underline">{t("common.retry")}</button></p>
                        : loadingOlder || (!loaded && delayed.size === 0) ? t("common.loading")
                        : paused ? <button onClick={() => void loadOlder()} className="underline">{t("discover.loadOlder")}</button>
                        : loaded && all.length === 0 && !hasOlder && t("discover.noImages")}
                </div>
                {hasOlder && <div ref={sentinelRef} className="h-1" />}
            </Scrollbar>
            {preview && <DiscoverPreview item={preview.item} source={sourceOf(preview)} src={rawUrl(preview)} uploadedAs={uploadedAs(preview)} onUpload={() => { setPreviewId(null); void addToUpload([preview]); }} onClose={() => setPreviewId(null)} />}
            {selected.length > 0 && <DiscoverTray items={selected} getSrc={thumbnailUrl} onSaved={setSaved} />}
        </div>
    );
}
