import { readImportFile, readImportPage } from "@/lib/api/generated/client";
import { DroppedLink } from "./droppedLink";
import { setFileOrigin } from "./fileOrigins";

/** The last part of an address without its extension, which is what a download would be called. */
function nameOf(address: string) {
    try {
        const last = new URL(address).pathname.split("/").filter(Boolean).pop() ?? "";
        return decodeURIComponent(last).replace(/\.\w{1,5}$/, "") || "image";
    } catch {
        return "image";
    }
}

/**
 * Gets the image that a dropped link leads to, through the server, because
 * browsers do not let a site read the files of another one. Undefined if there
 * is none.
 */
export async function readLinkedFile({ image, link }: DroppedLink): Promise<File | undefined> {
    let page = { url: link, title: undefined as string | undefined };
    if (!image) {
        const found = await readImportPage({ url: link! });
        // The one that the page wants to be shown for it comes first.
        image = found.images[0]?.url;
        page = { url: found.url, title: found.title };
        if (!image) return undefined;
    }
    const inline = image.startsWith("data:");
    const blob = inline ? await (await fetch(image)).blob() : await readImportFile({ url: image });
    const extension = blob.type.replace("image/", "").replace("jpeg", "jpg");
    // The upload queue recognises files that it already has by the time, among others.
    const file = new File([blob], `${inline ? "image" : nameOf(image)}.${extension}`, { type: blob.type, lastModified: 0 });
    rememberLink(file, { image: inline ? undefined : image, link: page.url }, page.title);
    return file;
}

/** Remembers a dropped link as the origin of a file. */
export function rememberLink(file: File, { image, link }: DroppedLink, pageTitle?: string) {
    const url = image?.startsWith("data:") ? link : image ?? link;
    if (url) setFileOrigin(file, { url, pageUrl: link, pageTitle });
}
