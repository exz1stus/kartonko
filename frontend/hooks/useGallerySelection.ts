"use client";

import { create, UseBoundStore, StoreApi } from "zustand";

/** A way to take images out of a gallery without deleting them. */
export interface Removal {
    key: string;
    label: string;
    /** Whether it changes the images, so only those who may edit them can do it. */
    needsOwner: boolean;
    /** Tells the user how it went, and returns the images that are still there. */
    run: (ids: number[]) => Promise<number[]>;
}

export interface GallerySelection {
    selectedIds: number[];
    imageOwners: Record<number, number>;
    draggingIds: number[];
    /** Taps select instead of opening. For touch screens, which have no Shift. */
    selectionMode: boolean;
    /** Where a range selected with Shift starts. */
    anchorId: number | null;
    /** What was selected before the rectangle that is being drawn. */
    sweepBase: number[] | null;
    /** What the Delete key can do besides deleting. */
    removals: Removal[];
    setRemovals: (removals: Removal[]) => void;
    /** Where selected images are added, unless the user chooses another board. */
    targetBoard: { id: number; name: string } | null;
    setTargetBoard: (board: { id: number; name: string } | null) => void;
    toggle: (id: number) => void;
    select: (ids: number[], anchorId: number | null) => void;
    selectMany: (ids: number[]) => void;
    setSweepBase: (ids: number[] | null) => void;
    registerImages: (images: { id: number; user_id: number }[]) => void;
    setSelectionMode: (enabled: boolean) => void;
    setDragging: (ids: number[]) => void;
    clear: () => void;
    reset: () => void;
}

const empty = () => ({
    selectedIds: [],
    imageOwners: {} as Record<number, number>,
    draggingIds: [],
    selectionMode: false,
    anchorId: null,
    sweepBase: null,
});
const stores = new Map<string, UseBoundStore<StoreApi<GallerySelection>>>();

function createSelectionStore() {
    return create<GallerySelection>((set) => ({
        ...empty(),
        // Those who set these also clear them, so a reset leaves them alone.
        removals: [],
        targetBoard: null,
        setDragging: (ids) => set({ draggingIds: ids }),
        setRemovals: (removals) => set({ removals }),
        setTargetBoard: (targetBoard) => set({ targetBoard }),
        toggle: (id) =>
            set((state) => ({
                selectedIds: state.selectedIds.includes(id)
                    ? state.selectedIds.filter((item) => item !== id)
                    : [...state.selectedIds, id],
                anchorId: id,
            })),
        select: (ids, anchorId) => set({ selectedIds: ids, anchorId }),
        selectMany: (ids) =>
            set({
                selectedIds: [...new Set(ids)],
                anchorId: ids.at(-1) ?? null,
            }),
        setSweepBase: (ids) => set({ sweepBase: ids }),
        registerImages: (images) =>
            set((state) => {
                if (images.every((image) => state.imageOwners[image.id] === image.user_id))
                    return state;
                const imageOwners = { ...state.imageOwners };
                for (const image of images) imageOwners[image.id] = image.user_id;
                return { imageOwners };
            }),
        setSelectionMode: (enabled) => set({ selectionMode: enabled }),
        clear: () => set({ selectedIds: [], draggingIds: [], anchorId: null }),
        reset: () => set({ ...empty() }),
    }));
}

const selectedSets = new WeakMap<number[], Set<number>>();
/** Every card asks this on every change, which is slow with a search through the list. */
export function isSelected({ selectedIds }: GallerySelection, id: number): boolean {
    let ids = selectedSets.get(selectedIds);
    if (!ids) selectedSets.set(selectedIds, ids = new Set(selectedIds));
    return ids.has(id);
}

/** A first rectangle is still being drawn, so panels should not open under it. */
export const isFirstSweep = ({ sweepBase }: GallerySelection) => sweepBase?.length === 0;

export function getGallerySelectionStore(scope: string) {
    let store = stores.get(scope);
    if (!store) {
        store = createSelectionStore();
        stores.set(scope, store);
    }
    return store;
}

export function useGallerySelection<T>(
    scope: string,
    selector: (state: GallerySelection) => T,
): T {
    return getGallerySelectionStore(scope)(selector);
}

export function getGallerySelectionState(scope: string): GallerySelection {
    return getGallerySelectionStore(scope).getState();
}

const useActiveScopeStore = create<{
    scope: string;
    setScope: (scope: string) => void;
}>((set) => ({ scope: "home", setScope: (scope) => set({ scope }) }));
export const useActiveGalleryScope = useActiveScopeStore;
export const setActiveGalleryScope = (scope: string) =>
    useActiveScopeStore.getState().setScope(scope);
