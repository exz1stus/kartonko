import type { AccessVisibility } from "@/lib/api/generated/model";

/**
 * Address of an image page. Images without a name are addressed by ID. The ID is
 * also part of the address with a name, because two users can use the same one.
 * Unlisted images only open for others by hash, which cannot be guessed.
 */
export function imagePath(image: { id: number; filename: string; hash: string; visibility: AccessVisibility }): string {
    if (image.visibility === "unlisted") return `/image/hash/${image.hash}`;
    return image.filename
        ? `/image/${encodeURIComponent(image.filename)}?id=${image.id}`
        : imageIdPath(image.id);
}

/** The gallery of a tag. */
export const tagPath = (tag: string) => `/tags?tag=${encodeURIComponent(tag)}`;

export const imageIdPath = (id: number) => `/image/id/${id}`;
