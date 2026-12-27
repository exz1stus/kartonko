/** What was dragged here from another website. At least one of the two is set. */
export interface DroppedLink {
    /** Address of an image, or its content if the page had it inline. */
    image?: string;
    /** Where a link leads to. It can be a page or an image. */
    link?: string;
}

const entities: Record<string, string> = { amp: "&", quot: '"', "#34": '"', "#39": "'", "#x27": "'", lt: "<", gt: ">" };
const decode = (text: string) => text.replace(/&(#?\w+);/g, (entity, name: string) => entities[name.toLowerCase()] ?? entity);

const isWeb = (address: string, ownOrigin: string) => {
    try {
        const { protocol, origin } = new URL(address);
        return (protocol === "https:" || protocol === "http:") && origin !== ownOrigin;
    } catch {
        return false;
    }
};

/**
 * Reads a dropped image or link. Browsers give the address of what is dragged,
 * and the HTML of it. For an image inside of a link, the address is the one of
 * the link. Links of this site are left out.
 */
export function readDroppedLink(data: Pick<DataTransfer, "getData">, ownOrigin: string): DroppedLink | null {
    const link = data.getData("text/uri-list").split(/\r?\n/).find((line) => line && !line.startsWith("#"))?.trim();
    const [, double, single, plain] = data.getData("text/html").match(/<img\b[^>]*?\ssrc\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))/i) ?? [];
    const image = decode(double ?? single ?? plain ?? "").trim();
    const found: DroppedLink = {};
    if (image.startsWith("data:image/") || isWeb(image, ownOrigin)) found.image = image;
    if (link && link !== image && isWeb(link, ownOrigin)) found.link = link;
    return found.image || found.link ? found : null;
}
