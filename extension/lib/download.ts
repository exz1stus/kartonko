import { largestInSrcset } from "./srcset.ts";

type Target = { tabId: number; frameIds: number[] };

/** Gets the image that was clicked, in the largest size the page offers. */
export async function downloadImage(
    srcUrl: string,
    tabId?: number,
    frameId = 0,
): Promise<Blob> {
    // Images can also be opened where there is no page to look at.
    const target =
        tabId !== undefined && tabId >= 0
            ? { tabId, frameIds: [frameId] }
            : undefined;

    const larger = target && (await findLarger(target, srcUrl));
    const urls = larger && larger !== srcUrl ? [larger, srcUrl] : [srcUrl];

    for (const url of urls) {
        const blob =
            (await fetchImage(url)) ??
            (target && (await fetchInPage(target, url)));
        if (blob) return blob;
    }
    throw new Error("The site did not let the image be downloaded.");
}

async function findLarger(
    target: Target,
    srcUrl: string,
): Promise<string | undefined> {
    const found = await runInPage(
        target,
        (src: string) => {
            const image = [...document.images].find(
                (img) => (img.currentSrc || img.src) === src && img.srcset,
            );
            return image && { srcset: image.srcset, base: document.baseURI };
        },
        [srcUrl],
    );
    const url = found && largestInSrcset(found.srcset);
    return url && URL.canParse(url, found.base)
        ? new URL(url, found.base).href
        : undefined;
}

async function fetchImage(url: string): Promise<Blob | undefined> {
    try {
        const response = await fetch(url);
        if (!response.ok) return undefined;
        const blob = await response.blob();
        // Sites that refuse often answer with a page instead of an error.
        return blob.size > 0 && !blob.type.startsWith("text/")
            ? blob
            : undefined;
    } catch {
        return undefined;
    }
}

/** Downloads as the page does, for blob: addresses and sites that check it. */
async function fetchInPage(
    target: Target,
    url: string,
): Promise<Blob | undefined> {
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
        [url],
    );
    return dataUrl ? fetchImage(dataUrl) : undefined;
}

/** Returns nothing on pages that extensions cannot access. */
async function runInPage<Result>(
    target: Target,
    func: (src: string) => Result,
    args: [string],
): Promise<Awaited<Result> | undefined> {
    try {
        const [injection] = await browser.scripting.executeScript({
            target,
            func,
            args,
        });
        return (injection?.result as Awaited<Result>) ?? undefined;
    } catch {
        return undefined;
    }
}
