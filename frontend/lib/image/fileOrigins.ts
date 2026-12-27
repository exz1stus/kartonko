import { linkDiscoverItem, putImportOrigin } from "@/lib/api/generated/client";

/** Where a file is from: the post in a source, or an address on the web. */
export type FileOrigin = {
    sourceId: number;
    itemId: string;
    /** The source is not for everybody, such as a private chat. */
    secret?: boolean;
} | {
    url: string;
    pageUrl?: string;
    pageTitle?: string;
};

/** Files have no place for this, and get lost of anything added to them when they are renamed. */
const origins = new WeakMap<File, FileOrigin>();

export const setFileOrigin = (file: File, origin: FileOrigin) => void origins.set(file, origin);
export const fileOrigin = (file: File) => origins.get(file);

export const isSecret = (origin: FileOrigin | undefined) => !!origin && "sourceId" in origin && !!origin.secret;

/** Remembers where an uploaded image of the user is from. */
export async function saveOrigin(origin: FileOrigin | undefined, imageId: number) {
    if (!origin) return;
    try {
        if ("url" in origin) await putImportOrigin({ image_id: imageId, url: origin.url, page_url: origin.pageUrl, page_title: origin.pageTitle });
        else await linkDiscoverItem(origin.sourceId, origin.itemId, { image_id: imageId });
    } catch (error) {
        // The image is there. A post may have been deleted since.
        console.warn("Could not remember where an image is from:", error);
    }
}
