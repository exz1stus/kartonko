"use client";
import { create } from "zustand";

export interface UploadPreview {
    id: string;
    /** The gallery that the file was dropped on. */
    place: string;
    url: string;
    ratio: number;
    /** SHA-256 of the file. The uploaded image has the same if it was not converted. */
    hash?: string;
    /** Set after the upload. */
    imageId?: number;
}

/** More would take a lot of memory, because these are the whole files. */
const MAX = 20;
/** The gallery may not show the image, such as when it is private. */
const KEEP_MS = 10_000;

/** Files that are shown in a gallery while they are uploaded, last one first like there. */
const useUploadPreviews = create<{ previews: UploadPreview[] }>(() => ({ previews: [] }));

export default useUploadPreviews;

export function discardPreviews(ids: string[]) {
    const { previews } = useUploadPreviews.getState();
    const gone = previews.filter(({ id }) => ids.includes(id));
    if (gone.length === 0) return;
    useUploadPreviews.setState({ previews: previews.filter((preview) => !gone.includes(preview)) });
    gone.forEach(({ url }) => URL.revokeObjectURL(url));
}

/** Shows files in a gallery right away. Call `finish` when none is uploaded any more. */
export function previewUploads(files: File[], place: string) {
    const shown = new Map(files.slice(0, MAX).map((file, index) => [file, { id: crypto.randomUUID(), index }]));
    const order = new Map([...shown.values()].map(({ id, index }) => [id, index]));
    const details = new Map<string, Pick<UploadPreview, "hash" | "imageId">>();

    const discard = (file: File) => {
        const entry = shown.get(file);
        shown.delete(file);
        if (entry) discardPreviews([entry.id]);
    };
    const update = (file: File, change: Pick<UploadPreview, "hash" | "imageId">) => {
        const id = shown.get(file)?.id;
        if (!id) return;
        details.set(id, { ...details.get(id), ...change });
        useUploadPreviews.setState(({ previews }) => ({ previews: previews.map((preview) => preview.id === id ? { ...preview, ...change } : preview) }));
    };

    for (const [file, { id }] of shown) {
        const url = URL.createObjectURL(file);
        const image = new Image();
        image.onload = () => {
            if (!shown.has(file) || !image.naturalWidth) return URL.revokeObjectURL(url);
            const preview = { id, place, url, ratio: image.naturalHeight / image.naturalWidth, ...details.get(id) };
            useUploadPreviews.setState(({ previews }) => {
                const own = [...previews.filter((other) => order.has(other.id)), preview].sort((a, b) => order.get(b.id)! - order.get(a.id)!);
                return { previews: [...own, ...previews.filter((other) => !order.has(other.id))] };
            });
        };
        // The browser cannot read every format that the server can.
        image.onerror = () => URL.revokeObjectURL(url);
        image.src = url;
    }

    return {
        discard,
        update,
        finish: () => {
            for (const [file, { id }] of [...shown]) {
                if (details.get(id)?.imageId === undefined) discard(file);
                else setTimeout(() => discard(file), KEEP_MS);
            }
        },
    };
}
