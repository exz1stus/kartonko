/** What browsers can show. Other formats are converted by the server. */
const WEB_FORMATS = ["jpg", "png", "gif"];

/** MIME subtypes and file extensions of every format that can be uploaded. */
const ALIASES: Record<string, string> = {
    jpg: "jpg", jpeg: "jpg", jfif: "jpg", pjpeg: "jpg",
    png: "png", apng: "png",
    gif: "gif",
    webp: "webp",
    avif: "avif", avifs: "avif",
    heic: "heic", heif: "heic", hif: "heic", "heic-sequence": "heic", "heif-sequence": "heic",
    jxl: "jxl",
    bmp: "bmp", dib: "bmp", "x-ms-bmp": "bmp", "x-bmp": "bmp",
    tif: "tiff", tiff: "tiff",
    ico: "ico", "x-icon": "ico", "vnd.microsoft.icon": "ico",
    psd: "psd", "vnd.adobe.photoshop": "psd", "x-photoshop": "psd",
};

/** For file pickers. Systems do not know the type of some of the extensions. */
export const IMAGE_ACCEPT = ["image/*", ...Object.keys(ALIASES).filter((name) => /^[a-z]+$/.test(name)).map((name) => `.${name}`)].join(",");

const extension = (name: string) => name.includes(".") ? name.split(".").pop()!.toLowerCase() : "";

/** The format that a file claims to have, or undefined if it cannot be uploaded. */
export function declaredFormat(file: File): string | undefined {
    return ALIASES[file.type.split("/")[1] ?? ""] ?? (file.type.startsWith("image/") ? undefined : ALIASES[extension(file.name)]);
}

/** Names the format of a file for messages, also if it cannot be uploaded. */
export const formatLabel = (file: File) => extension(file.name) || file.type.split("/")[1] || "?";

export interface Conversion {
    from: string;
    /** "jpg" becomes PNG instead if the image is transparent. */
    to: "jpg" | "png" | "gif";
}

const text = (bytes: Uint8Array, start: number, end: number) => String.fromCharCode(...bytes.subarray(start, end));

/** Same as Detect in backend/internal/image/convert/detect.go, which has the final say. */
function detectFormat(bytes: Uint8Array): string | undefined {
    const start = text(bytes, 0, 12);
    if (start.startsWith("\xff\xd8\xff")) return "jpg";
    if (start.startsWith("\x89PNG")) return "png";
    if (start.startsWith("GIF8")) return "gif";
    if (start.startsWith("BM")) return "bmp";
    if (start.startsWith("II*\0") || start.startsWith("MM\0*")) return "tiff";
    if (start.startsWith("8BPS")) return "psd";
    if (start.startsWith("\0\0\x01\0")) return "ico";
    if (start.startsWith("\xff\x0a") || start.startsWith("\0\0\0\x0cJXL ")) return "jxl";
    if (start.startsWith("RIFF") && start.endsWith("WEBP")) return "webp";
    if (start.slice(4, 8) === "ftyp") {
        const brands = text(bytes, 8, Math.min(bytes.length, bytes[2] * 256 + bytes[3]));
        if (/avi[fs]/.test(brands)) return "avif";
        if (/hei[cxms]|hev[cx]/.test(brands)) return "heic";
    }
    return undefined;
}

function isAnimated(format: string, bytes: Uint8Array): boolean {
    if (format === "webp") return text(bytes, 12, 16) === "VP8X" && (bytes[20] & 2) !== 0;
    return format === "avif" && text(bytes, 8, 12) === "avis";
}

/**
 * Tells what the server will convert a file to, or undefined if it stays as it
 * is. Looks at the content, because many files have the wrong extension.
 */
export async function findConversion(file: Blob): Promise<Conversion | undefined> {
    const bytes = new Uint8Array(await file.slice(0, 256).arrayBuffer());
    const from = detectFormat(bytes);
    if (!from || WEB_FORMATS.includes(from)) return undefined;
    if (isAnimated(from, bytes)) return { from, to: "gif" };
    return { from, to: ["bmp", "tiff", "ico", "psd"].includes(from) ? "png" : "jpg" };
}
