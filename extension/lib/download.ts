import { isImageAddress, isLarger, sameShape, type Size } from "./original.ts";
import { largestInSrcset } from "./srcset.ts";

export type Clicked = {
    srcUrl: string;
    /** Where the image links to. */
    linkUrl?: string;
    tabId?: number;
    frameId?: number;
};

export type Download = {
    image: Blob;
    /** Only a preview, because the original is a video. */
    ofVideo: boolean;
};

type Target = { tabId: number; frameIds: number[] };
type Picture = { blob: Blob; size?: Size };

/** Gets the image that was clicked, or its original if that was a preview. */
export async function downloadImage(clicked: Clicked): Promise<Download> {
    const { srcUrl, linkUrl, tabId, frameId = 0 } = clicked;
    // Images can also be opened where there is no page to look at.
    const target =
        tabId !== undefined && tabId >= 0
            ? { tabId, frameIds: [frameId] }
            : undefined;

    const [shown, linked, mentioned] = await Promise.all([
        download(srcUrl, target),
        linkUrl && linkUrl !== srcUrl
            ? download(linkUrl, isImageAddress(linkUrl) ? target : undefined)
            : undefined,
        target ? findMentioned(target, srcUrl) : [],
    ]);

    // Previews usually link to their original, but may be a cropped part of it.
    // Icons that stand for a file are smaller than it, like previews.
    if (linked && linked !== "video") {
        if (!usable(shown) || !linked.size || !shown.size) return found(linked);
        if (!isLarger(shown.size, linked.size)) return found(linked);
    }

    let best = usable(shown) ? shown : undefined;
    for (const url of mentioned) {
        const other = await download(url, target);
        if (!usable(other)) continue;
        // Pages mention other images too, which have another shape.
        if (
            !best ||
            (best.size &&
                other.size &&
                sameShape(best.size, other.size) &&
                isLarger(other.size, best.size))
        ) {
            best = other;
        }
    }
    if (best) return found(best, linked === "video");
    throw new Error(await explainFailure(srcUrl));
}

async function explainFailure(url: string): Promise<string> {
    if (!navigator.onLine) {
        return "You are offline, so the image could not be downloaded.";
    }
    if (!(await browser.permissions.contains({ origins: ["<all_urls>"] }))) {
        return "Chrome does not let the extension download from this site. Save the image again and allow access to all sites.";
    }
    const site = new URL(url).host || "The site";
    return `${site} did not allow the download. Open the image in its own tab and save it there.`;
}

function usable(result: Picture | "video" | undefined): result is Picture {
    return result !== undefined && result !== "video";
}

function found({ blob }: Picture, ofVideo = false): Download {
    return { image: blob, ofVideo };
}

/** Finds what the page says about larger versions of an image. */
async function findMentioned(
    target: Target,
    srcUrl: string,
): Promise<string[]> {
    const page = await runInPage(
        target,
        (src: string) => {
            const image = [...document.images].find(
                (img) => (img.currentSrc || img.src) === src,
            );
            if (!image) return null;
            const attributes = [image, image.closest("a")]
                .flatMap((element) => [...(element?.attributes ?? [])])
                .filter(({ name }) => name.startsWith("data-"));
            return {
                srcset: image.srcset,
                values: attributes.map(({ value }) => value),
                base: document.baseURI,
            };
        },
        srcUrl,
    );
    if (!page) return [];

    const urls = [largestInSrcset(page.srcset), ...page.values.filter(isImageAddress)]
        .filter((url) => url !== undefined)
        .filter((url) => URL.canParse(url, page.base))
        .map((url) => new URL(url, page.base).href)
        .filter((url) => url !== srcUrl);
    return [...new Set(urls)].slice(0, 5);
}

/** With a target, it is tried from the page too. */
async function download(
    url: string,
    target?: Target,
): Promise<Picture | "video" | undefined> {
    const result =
        (await fetchImage(url)) ?? (target && (await fetchInPage(target, url)));
    if (!result || result === "video") return result;
    return { blob: result, size: await measure(result) };
}

/** Returns nothing for formats that only the server can read. */
async function measure(blob: Blob): Promise<Size | undefined> {
    try {
        const bitmap = await createImageBitmap(blob);
        const { width, height } = bitmap;
        bitmap.close();
        return { width, height };
    } catch {
        return undefined;
    }
}

async function fetchImage(url: string): Promise<Blob | "video" | undefined> {
    const stop = new AbortController();
    try {
        const response = await fetch(url, { signal: stop.signal });
        const type = response.headers.get("content-type") ?? "";
        // Links can lead anywhere, and sites that refuse often answer with a
        // page. Files without a proper type are left to the server.
        if (
            response.ok &&
            /^(image\/(?!svg)|application\/octet-stream|binary\/|$)/.test(type)
        ) {
            const blob = await response.blob();
            return blob.size > 0 ? blob : undefined;
        }
        stop.abort();
        return response.ok && type.startsWith("video/") ? "video" : undefined;
    } catch {
        return undefined;
    }
}

/** Downloads as the page does, for blob: addresses and sites that check it. */
async function fetchInPage(
    target: Target,
    url: string,
): Promise<Blob | "video" | undefined> {
    // Only JSON gets out of the page, so the image is passed as a data: address.
    const dataUrl = await runInPage(
        target,
        async (src: string) => {
            try {
                const response = await fetch(src);
                if (!response.ok) return null;
                const blob = await response.blob();
                return await new Promise<string | null>((resolve) => {
                    const reader = new FileReader();
                    reader.onload = () => resolve(reader.result as string);
                    reader.onerror = () => resolve(null);
                    reader.readAsDataURL(blob);
                });
            } catch {
                return null;
            }
        },
        url,
    );
    return dataUrl ? fetchImage(dataUrl) : undefined;
}

/** Returns nothing on pages that extensions cannot access. */
async function runInPage<Result>(
    target: Target,
    func: (arg: string) => Result,
    arg: string,
): Promise<Awaited<Result> | undefined> {
    try {
        const [injection] = await browser.scripting.executeScript({
            target,
            func,
            args: [arg],
        });
        return (injection?.result as Awaited<Result>) ?? undefined;
    } catch {
        return undefined;
    }
}
