"use client";
import { create } from "zustand";
import { AccessVisibility, ImageMetadata } from "@/lib/api/generated/model";
import { FileOrigin, fileOrigin, isSecret } from "@/lib/image/fileOrigins";
import { UploadAction, UploadIntent, mergeUploadActions } from "@/lib/image/uploadIntent";

export interface UploadItem {
    id: string;
    file: File;
    name: string;
    tags: string[];
    newTags: string[];
    actions: UploadAction[];
    completedActions: string[];
    uploadedImageId?: number;
    error?: string;
    visibility?: AccessVisibility | null;
    /** Similar images that the user says are different. */
    notDuplicateOf?: number[];
    /** The post that the file is from. */
    origin?: FileOrigin;
    /** The uploaded image that this one is a copy of. */
    duplicateOf?: ImageMetadata;
}

interface UploadStore {
    items: UploadItem[];
    commonActions: UploadAction[];
    /** Of the images in the queue, except for those of secret sources. Null is the default of the user. */
    visibility: AccessVisibility | null;
    /** Images of secret sources are private until the user chooses for them. */
    setVisibility: (visibility: AccessVisibility, secret: boolean) => void;
    hydrated: boolean;
    setHydrated: (hydrated: boolean) => void;
    setCommonActions: (actions: UploadAction[]) => void;
    hasFile: (file: File) => boolean;
    addFiles: (files: File[], intent?: UploadIntent, notDuplicateOf?: Map<File, number[]>) => void;

    setItems: (items: UploadItem[]) => void;
    updateMetadata: (
        index: number,
        updates: Partial<Omit<UploadItem, "file">>,
    ) => void;
    removeItems: (ids: string[]) => void;
    markUploaded: (id: string, imageId: number) => void;
    markActionComplete: (id: string, actionKey: string) => void;
    setItemError: (id: string, error?: string, duplicateOf?: ImageMetadata) => void;
    allowSimilar: (id: string, imageIds: number[]) => void;
    clearStore: () => void;
}

export const selectGlobalNewTags = (state: {
    items: UploadItem[];
}): string[] => {
    const allTags = state.items.flatMap((item) => item.newTags);
    return Array.from(new Set(allTags));
};

const isSameFile = (first: File, second: File) =>
    first.name === second.name && first.size === second.size && first.lastModified === second.lastModified;

const useUploadStore = create<UploadStore>((set, get) => ({
    items: [],
    commonActions: [],
    visibility: null,
    setVisibility: (visibility, secret) => set((state) => ({
        visibility: secret ? state.visibility : visibility,
        items: state.items.map((item) => isSecret(item.origin) === secret ? { ...item, visibility } : item),
    })),
    hydrated: false,
    setHydrated: (hydrated) => set({ hydrated }),
    setCommonActions: (actions) => set((state) => ({
        commonActions: actions,
        items: state.items.map((item) => ({ ...item, actions })),
    })),
    hasFile: (file) => {
        return get().items.some(
            (storedItem) =>
                isSameFile(storedItem.file, file),
        );
    },
    setItems: (items) => set({ items }),
    addFiles: (files, intent = {}, notDuplicateOf) =>
        set((state) => {
            const commonActions = mergeUploadActions(state.commonActions, intent.actions ?? []);
            const items = [...state.items];
            files.forEach((file) => {
                const existingIndex = items.findIndex((item) => isSameFile(item.file, file));
                if (existingIndex >= 0) {
                    const existing = items[existingIndex];
                    items[existingIndex] = {
                        ...existing,
                        tags: existing.uploadedImageId ? existing.tags : [...new Set([...existing.tags, ...(intent.tags ?? [])])],
                        actions: commonActions,
                    };
                    return;
                }
                const dotIndex = file.name.lastIndexOf(".");
                const baseName =
                    dotIndex !== -1
                        ? file.name.substring(0, dotIndex)
                        : file.name;
                const origin = fileOrigin(file);
                items.push({
                    id: crypto.randomUUID(),
                    file,
                    name: baseName,
                    tags: [...new Set(intent.tags ?? [])],
                    newTags: [],
                    actions: commonActions,
                    completedActions: [],
                    notDuplicateOf: notDuplicateOf?.get(file),
                    origin,
                    visibility: isSecret(origin) ? "private" : state.visibility,
                });
            });
            return { items: items.map((item) => ({ ...item, actions: commonActions })), commonActions };
        }),
    updateMetadata: (index, updates) =>
        set((state) => ({
            items: state.items.map((item, i) =>
                i === index ? { ...item, ...updates } : item,
            ),
        })),
    removeItems: (ids) => set((state) => {
        const removed = new Set(ids);
        return { items: state.items.filter((item) => !removed.has(item.id)) };
    }),
    markUploaded: (id, imageId) => set((state) => ({ items: state.items.map((item) => item.id === id ? { ...item, uploadedImageId: imageId, error: undefined } : item) })),
    markActionComplete: (id, actionKey) => set((state) => ({ items: state.items.map((item) => item.id === id ? { ...item, completedActions: [...new Set([...item.completedActions, actionKey])], error: undefined } : item) })),
    setItemError: (id, error, duplicateOf) => set((state) => ({ items: state.items.map((item) => item.id === id ? { ...item, error, duplicateOf } : item) })),
    allowSimilar: (id, imageIds) => set((state) => ({ items: state.items.map((item) => item.id === id ? { ...item, notDuplicateOf: [...new Set([...(item.notDuplicateOf ?? []), ...imageIds])] } : item) })),
    clearStore: () => set({ items: [] }),
}));

export default useUploadStore;
