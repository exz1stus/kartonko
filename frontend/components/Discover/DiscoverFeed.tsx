"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { ArrowUp, Check } from "lucide-react";
import { useInView } from "react-intersection-observer";
import { toast } from "sonner";
import GalleryImageGrid from "@/components/Gallery/GalleryImageGrid";
import GallerySelectionControls from "@/components/Gallery/GallerySelectionControls";
import Scrollbar from "@/components/template/Scrollbar";
import { useTranslations } from "@/contexts/LocaleContext";
import useDiscoverFeed from "@/hooks/useDiscoverFeed";
import { getGallerySelectionState, useGallerySelection } from "@/hooks/useGallerySelection";
import { getGetRawDiscoverItemUrl } from "@/lib/api/generated/client";
import { DiscoverItem, ImageMetadata } from "@/lib/api/generated/model";
import { DISCOVER_SCOPE, selectionId } from "@/lib/discover/selection";
import { imageIdPath } from "@/lib/image/imagePath";
import DiscoverPreview from "./DiscoverPreview";
import DiscoverTray from "./DiscoverTray";

/** How often to check which older items are on screen and need a refresh. */
const VISIBLE_CHECK_MS = 5000;

export default function DiscoverFeed({ sourceId }: { sourceId: number }) {
    const { t } = useTranslations();
    const { feed, delayed, loadingOlder, error, paused, loadOlder, refreshItems, setSaved } = useDiscoverFeed(sourceId);
    const scrollRef = useRef<HTMLDivElement>(null);
    // Newer items wait while the user is scrolled down, so that nothing moves.
    const [heldAfter, setHeldAfter] = useState<string | null>(null);
    const [previewId, setPreviewId] = useState<string | null>(null);
    const selectedIds = useGallerySelection(DISCOVER_SCOPE, (state) => state.selectedIds);
    const { ref: sentinelRef, inView } = useInView({ rootMargin: "400px" });

    const all = useMemo(() => feed?.items ?? [], [feed]);
    const items = useMemo(() => heldAfter === null
        ? all
        : all.filter((item) => new Date(item.posted_at) <= new Date(heldAfter)), [all, heldAfter]);
    const byNumber = useMemo(() => new Map(all.map((item) => [selectionId(sourceId, item.id), item])), [all, sourceId]);
    const images = useMemo(() => items.map((item): ImageMetadata => ({
        id: selectionId(sourceId, item.id),
        width: item.width,
        height: item.height,
        filename: "",
        hash: "",
        tags: [],
        format: "",
        user_id: 0,
        uploaded_at: item.posted_at,
        embedding_status: "",
    })), [items, sourceId]);

    const rawUrl = (item: DiscoverItem) => `/api${getGetRawDiscoverItemUrl(sourceId, item.id)}?v=${item.version}`;
    const selected = selectedIds.flatMap((id) => byNumber.get(id) ?? []);
    const preview = all.find((item) => item.id === previewId);
    const next = feed?.next ?? null;

    useEffect(() => {
        if (inView && next && !loadingOlder && !error && !paused) void loadOlder();
    }, [inView, next, loadingOlder, error, paused, loadOlder]);

    // Forget selected items that were deleted from the source.
    useEffect(() => {
        if (!feed) return;
        const { selectedIds, selectMany } = getGallerySelectionState(DISCOVER_SCOPE);
        const present = selectedIds.filter((id) => byNumber.has(id));
        if (present.length === selectedIds.length) return;
        selectMany(present);
        toast.message(t("discover.deleted", { count: selectedIds.length - present.length }));
    }, [feed, byNumber, t]);

    useEffect(() => {
        const timer = setInterval(() => {
            const view = scrollRef.current?.getBoundingClientRect();
            if (!view) return;
            const visible = [...scrollRef.current!.querySelectorAll<HTMLElement>("[data-gallery-image-id]")].filter((card) => {
                const rect = card.getBoundingClientRect();
                return rect.bottom > view.top && rect.top < view.bottom;
            });
            void refreshItems(visible.flatMap((card) => byNumber.get(Number(card.dataset.galleryImageId))?.id ?? []));
        }, VISIBLE_CHECK_MS);
        return () => clearInterval(timer);
    }, [byNumber, refreshItems]);

    useEffect(() => {
        const element = scrollRef.current;
        if (!element) return;
        const onScroll = () => {
            if (element.scrollTop <= 50) setHeldAfter(null);
            else setHeldAfter((current) => current ?? all[0]?.posted_at ?? null);
        };
        element.addEventListener("scroll", onScroll, { passive: true });
        return () => element.removeEventListener("scroll", onScroll);
    }, [all]);

    const newCount = all.length - items.length;
    return (
        <div className="relative flex flex-col flex-1 min-h-0">
            <div className="flex justify-between items-center py-2 pl-4 border-surface-20 border-b shrink-0">
                <span role="status" className="flex items-center gap-2 text-muted-foreground text-sm">
                    <span aria-hidden="true" className={`rounded-full size-2 ${delayed ? "bg-amber-500" : feed ? "bg-green-500" : "bg-surface-30"}`} />
                    {delayed ? t("discover.delayed") : feed ? t("discover.live") : t("common.loading")}
                </span>
                <GallerySelectionControls scope={DISCOVER_SCOPE} images={images} />
            </div>
            {newCount > 0 && (
                <button
                    type="button"
                    onClick={() => scrollRef.current?.scrollTo({ top: 0, behavior: "smooth" })}
                    className="top-16 left-1/2 z-30 absolute inline-flex items-center gap-1 bg-surface-0 shadow-lg px-4 py-2 border border-surface-30 rounded-full text-sm -translate-x-1/2"
                >
                    <ArrowUp size={16} />{t("discover.showNew", { count: newCount })}
                </button>
            )}
            <Scrollbar ref={scrollRef} className="min-h-0 overflow-x-hidden overscroll-contain">
                <GalleryImageGrid
                    images={images}
                    selectionScope={DISCOVER_SCOPE}
                    getExternalSrc={(image) => rawUrl(byNumber.get(image.id)!)}
                    onImageClick={(image) => setPreviewId(byNumber.get(image.id)?.id ?? null)}
                    renderAction={(image) => {
                        const imageId = byNumber.get(image.id)?.image_id;
                        return imageId ? (
                            <Link href={imageIdPath(imageId)} aria-label={t("discover.savedImage")} title={t("discover.savedImage")} className="flex justify-center items-center bg-green-600 shadow-md rounded-full size-8 text-white">
                                <Check size={16} />
                            </Link>
                        ) : null;
                    }}
                />
                {feed && all.length === 0 && !next && <p className="p-6 text-muted-foreground text-center">{t("discover.noImages")}</p>}
                {error && <p role="alert" className="p-3 text-red-500 text-center">{error} <button onClick={() => void loadOlder()} className="underline">{t("common.retry")}</button></p>}
                {paused && !error && <p className="p-3 text-center"><button onClick={() => void loadOlder()} className="underline">{t("discover.loadOlder")}</button></p>}
                {loadingOlder && <p role="status" className="p-3 text-muted-foreground text-center">{t("common.loading")}</p>}
                {next && <div ref={sentinelRef} className="h-1" />}
            </Scrollbar>
            {preview && <DiscoverPreview item={preview} src={rawUrl(preview)} onClose={() => setPreviewId(null)} />}
            {selected.length > 0 && <DiscoverTray sourceId={sourceId} items={selected} getSrc={rawUrl} onSaved={setSaved} />}
        </div>
    );
}
