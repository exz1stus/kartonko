"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ArrowLeft, FolderSearch, Images, Link2, Plus, SlidersHorizontal } from "lucide-react";
import { toast } from "sonner";
import {
    BoardItemResponse,
    BoardResponse,
    ImageMetadata,
} from "@/lib/api/generated/model";
import { listBoardImages } from "@/lib/api/generated/client";
import { useAuth } from "@/contexts/AuthContext";
import { useTranslations } from "@/contexts/LocaleContext";
import useInfiniteScroll from "@/hooks/useInfiniteScroll";
import useRememberedSearch from "@/hooks/useRememberedSearch";
import useRemovals, { removeFromBoard } from "@/hooks/useRemovals";
import GalleryToolbar from "@/components/Gallery/GalleryToolbar";
import InfiniteImageGrid from "@/components/Gallery/InfiniteImageGrid";
import Scrollbar from "@/components/template/Scrollbar";
import VisibilityBadge from "@/components/VisibilityBadge";
import { bar, chip, iconButton, secondaryButton } from "@/components/controls";
import {
    ResizableHandle,
    ResizablePanel,
    ResizablePanelGroup,
} from "@/components/ui/resizable";
import { copyText } from "@/lib/copyText";
import { addImagesToBoard, BoardImagesAdded, boardImagesAddedEvent } from "@/lib/image/addImagesToBoard";
import { imagesDeletedEvent } from "@/lib/image/deletedImages";
import { emptyForUnknownUser, isQueryEmpty, SearchQuery } from "@/lib/query";
import { describeQuery } from "@/lib/searchLanguage";
import BoardImagePicker from "./BoardImagePicker";
import BoardSettings from "./BoardSettings";

const emptySearch: SearchQuery = {};

/** Only the server can match the rest, so such images show up with the next search. */
const matches = (query: SearchQuery, image: ImageMetadata) =>
    !query.text && !query.semantic && !query.filter && !query.similar && !query.username &&
    image.filename.toLowerCase().startsWith((query.prefix ?? "").toLowerCase()) &&
    (query.tags ?? []).every((tag) => image.tags?.includes(tag));

export default function BoardDetail({
    initialBoard,
    initialItems,
    initialImageIds,
    initialPickerImages,
}: {
    initialBoard: BoardResponse;
    initialItems: BoardItemResponse[];
    initialImageIds: number[];
    initialPickerImages: ImageMetadata[];
}) {
    const router = useRouter();
    const { user } = useAuth();
    const { t } = useTranslations();
    const [board, setBoard] = useState(initialBoard);
    const [editing, setEditing] = useState(false);
    const [adding, setAdding] = useState(false);
    /** Added while the page is open. */
    const [addedItems, setAddedItems] = useState<BoardItemResponse[]>([]);
    const page = `board:${initialBoard.id}`;
    const { search: restored, saveSearch } = useRememberedSearch(page);
    const [search, setSearch] = useState<SearchQuery>(restored?.query ?? emptySearch);
    /** All images of the board, if the user can add some. */
    const [membershipIds, setMembershipIds] = useState(() => new Set(initialImageIds));
    const [wide, setWide] = useState(false);
    useEffect(() => {
        const media = window.matchMedia("(min-width: 1024px)");
        const update = () => setWide(media.matches);
        update();
        media.addEventListener("change", update);
        return () => media.removeEventListener("change", update);
    }, []);
    const canEdit =
        !!user && (user.id === board.user_id || user.privilege === "Moderator");
    // Smart boards choose their images on their own.
    const canAdd = canEdit && !board.search;
    const fetchPage = useCallback(
        (query: SearchQuery, cursor: number, limit: number) =>
            emptyForUnknownUser(query, listBoardImages(initialBoard.id, { ...query, key: initialBoard.slug, cursor, limit })),
        [initialBoard.id, initialBoard.slug],
    );
    const { items, removeItems, ...results } = useInfiniteScroll({
        query: search,
        fetchFn: fetchPage,
        requestSize: 24,
        initRequestSize: 24,
        initialItems: restored ? [] : initialItems,
        initialReachedEnd: !restored && initialItems.length < 24,
        page,
    });

    const images = useMemo(() => {
        const all = [...items, ...addedItems.filter((item) => matches(search, item.image_metadata))];
        return [...new Map(all.map(({ image_metadata }) => [image_metadata.id, image_metadata])).values()];
    }, [addedItems, items, search]);

    /** Stops showing images, which may still be on the board. */
    const hide = useCallback((ids: number[]) => {
        removeItems((item) => ids.includes(item.image_metadata.id));
        setAddedItems((current) => current.filter((item) => !ids.includes(item.image_metadata.id)));
    }, [removeItems]);

    /** Follows images that left the board. */
    const forget = useCallback((ids: number[]) => {
        const left = ids.filter((id) => membershipIds.has(id) || images.some((image) => image.id === id));
        if (left.length === 0) return;
        hide(left);
        setBoard((current) => ({ ...current, image_count: Math.max(0, current.image_count - left.length) }));
        setMembershipIds((current) => new Set([...current].filter((id) => !left.includes(id))));
    }, [hide, images, membershipIds]);

    useEffect(() => {
        const onImagesDeleted = (event: Event) => forget((event as CustomEvent<number[]>).detail);
        const onImagesAdded = (event: Event) => {
            const { boardId, items } = (event as CustomEvent<BoardImagesAdded>).detail;
            const added = items.filter((item) => !membershipIds.has(item.image_metadata.id));
            if (boardId !== board.id || added.length === 0) return;
            setBoard((current) => ({ ...current, image_count: current.image_count + added.length }));
            setAddedItems((current) => [...added, ...current]);
            setMembershipIds((current) => new Set([...current, ...added.map((item) => item.image_metadata.id)]));
        };
        window.addEventListener(imagesDeletedEvent, onImagesDeleted);
        window.addEventListener(boardImagesAddedEvent, onImagesAdded);
        return () => {
            window.removeEventListener(imagesDeletedEvent, onImagesDeleted);
            window.removeEventListener(boardImagesAddedEvent, onImagesAdded);
        };
    }, [board.id, forget, membershipIds]);

    const scope = `board:${board.id}:gallery`;
    useRemovals(scope, {
        tags: [...(board.search?.tags ?? []), ...(search.tags ?? [])],
        // Without the tag, a smart board does not have the image any more.
        onUntagged: board.search ? forget : hide,
        board: canAdd ? board : undefined,
        onRemoved: forget,
    });

    const onSaved = (updated: BoardResponse) => {
        const path = `/board/${encodeURIComponent(updated.slug)}`;
        // Another search shows other images, which only a new page loads.
        if (board.search && JSON.stringify(updated.search) !== JSON.stringify(board.search)) return window.location.assign(path);
        setBoard(updated);
        setEditing(false);
        if (updated.slug !== board.slug) router.replace(path);
        else router.refresh();
    };

    const copyLink = async () => {
        if (await copyText(new URL(`/board/${encodeURIComponent(board.slug)}`, window.location.href).href)) toast.success(t("image.linkCopied"));
        else toast.error(t("image.copyFailed"));
    };

    const addImages = async (imageIds: number[]) => {
        const missing = [...new Set(imageIds)].filter((id) => !membershipIds.has(id));
        if (missing.length === 0) return void toast.message(t("boards.allAlready"));
        const { added, failed } = await addImagesToBoard(board.id, missing);
        if (added.length > 0) toast.success(t("boards.added", { count: added.length, name: board.name }));
        if (failed > 0) toast.error(t("boards.addFailed", { count: failed, name: board.name }));
    };

    /** Images that are dragged from the board to the others leave it. */
    const dropOnPicker = async (imageIds: number[], sourceBoardId?: number) => {
        if (sourceBoardId !== board.id) return addImages(imageIds);
        const { removed, failed } = await removeFromBoard(board.id, imageIds.filter((id) => membershipIds.has(id)));
        forget(removed);
        if (removed.length > 0) toast.success(t("boards.removed", { count: removed.length, name: board.name }));
        if (failed.length > 0) toast.error(t("boards.removeFailed", { count: failed.length }));
    };

    const gallery = (
        <div className="flex flex-col h-full min-h-0">
            <GalleryToolbar
                scope={scope}
                images={images}
                searching={results.loading && items.length === 0}
                initialQuery={restored?.query ?? emptySearch}
                initialSimilar={restored?.similar}
                onQueryChange={(next, similar) => {
                    setSearch(next);
                    saveSearch(next, similar);
                }}
            />
            <Scrollbar className="flex-1 min-h-0 overflow-x-hidden overscroll-contain">
                <InfiniteImageGrid
                    onImagesDropped={canAdd ? (imageIds, sourceBoardId) => { if (sourceBoardId !== board.id) void addImages(imageIds); } : undefined}
                    dropIntent={{ tags: search.tags, actions: canAdd ? [{ kind: "add_to_board", boardId: board.id, boardName: board.name }] : [] }}
                    images={images}
                    dragSourceBoardId={board.id}
                    selectionScope={scope}
                    loading={results.loading}
                    reachedEnd={results.reachedEnd}
                    error={results.error}
                    retry={results.retry}
                    sentinelRef={results.sentinelRef}
                    gridRef={results.gridRef}
                    emptyMessage={t(isQueryEmpty(search) ? "boards.emptyDetail" : "gallery.noResults")}
                />
            </Scrollbar>
        </div>
    );

    const picker = canAdd && adding && (
        <BoardImagePicker
            boardId={board.id}
            boardName={board.name}
            boardImageIds={membershipIds}
            initialImages={initialPickerImages}
            onImagesDropped={(imageIds, sourceBoardId) => void dropOnPicker(imageIds, sourceBoardId)}
            onClose={() => setAdding(false)}
        />
    );

    return (
        <div className="flex flex-col h-full min-h-0 overflow-hidden">
            <title>{`${board.name} | kartonko`}</title>
            <div className={bar}>
                <Link href="/boards" aria-label={t("nav.boards")} title={t("nav.boards")} className={chip(false)}><ArrowLeft size={16} /><span className="hidden sm:inline">{t("nav.boards")}</span></Link>
                <div className="flex flex-1 items-center gap-3 px-3 border-surface-20 border-l min-w-0 h-9">
                    <h1 title={board.name} className="font-medium truncate">{board.name}</h1>
                    <span title={`${board.image_count} ${t(board.image_count === 1 ? "common.image" : "common.images")}`} className="inline-flex items-center gap-1.5 text-muted-foreground text-sm tabular-nums shrink-0"><Images size={14} aria-hidden="true" />{board.image_count}</span>
                    {board.visibility !== "public" && <span className="hidden sm:inline shrink-0"><VisibilityBadge visibility={board.visibility} /></span>}
                    {board.search && <span title={t("boards.smartHelp")} className="hidden md:inline-flex items-center gap-1.5 min-w-0 text-muted-foreground text-sm"><FolderSearch size={14} className="shrink-0" /><span className="truncate">{describeQuery(board.search)}</span></span>}
                </div>
                {board.visibility !== "private" && <button type="button" onClick={() => void copyLink()} aria-label={t("image.copyLink")} title={t("image.copyLink")} className={iconButton}><Link2 size={18} /></button>}
                {canAdd && <button type="button" aria-pressed={adding} aria-label={t("boards.addImages")} title={t("boards.addImages")} onClick={() => setAdding(!adding)} className={adding ? chip(true) : secondaryButton}><Plus size={16} /><span className="hidden sm:inline">{t("boards.addImages")}</span></button>}
                {canEdit && <button type="button" aria-label={t("boards.edit")} title={t("boards.edit")} onClick={() => setEditing(true)} className={secondaryButton}><SlidersHorizontal size={16} /><span className="hidden sm:inline">{t("boards.edit")}</span></button>}
            </div>
            {board.description && <p className="px-4 py-2 border-surface-20 border-b max-h-20 overflow-y-auto text-muted-foreground text-sm whitespace-pre-wrap shrink-0">{board.description}</p>}
            <div className="flex-1 min-h-0">
                {!picker ? gallery : wide ? (
                    <ResizablePanelGroup direction="horizontal">
                        <ResizablePanel defaultSize={62} minSize={35} className="min-w-0 overflow-hidden">{gallery}</ResizablePanel>
                        <ResizableHandle withHandle className="border-surface-20 border-x" />
                        <ResizablePanel defaultSize={38} minSize={25} className="min-w-0 overflow-hidden">{picker}</ResizablePanel>
                    </ResizablePanelGroup>
                ) : picker}
            </div>
            {editing && <BoardSettings board={board} onSaved={onSaved} onClose={() => setEditing(false)} />}
        </div>
    );
}
