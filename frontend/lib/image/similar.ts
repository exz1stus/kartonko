import { getSimilarImage, postSimilarImage } from "@/lib/api/generated/client";
import { GALLERY_IMAGES_MIME, readDraggedImageIds } from "@/lib/image/galleryDrag";
import { drawImage, toSmallJpeg } from "@/lib/image/shrinkImage";

export interface SimilarImage {
    /** Value for the `similar` parameter of a search. */
    vector: string;
    /** Address of a small picture. */
    preview: string;
}

/** The model looks at images in a lower resolution than this. */
const MAX_SIZE = 896;
const PREVIEW_SIZE = 64;

export function canDropImage(data: DataTransfer): boolean {
    return data.types.includes(GALLERY_IMAGES_MIME) || data.types.includes("Files");
}

export const uploadedImagePreview = (id: number) => `/apilocal/image/${id}/thumb`;

/** Address of the gallery with images similar to an uploaded one. */
export const similarImagesPath = (id: number) => `/?similar=${id}`;

/** Prepares what was dropped: an image from the gallery, or else a file. */
export async function prepareDroppedImage(data: DataTransfer): Promise<SimilarImage> {
    // The drop data is only readable before the first await.
    const [id] = readDraggedImageIds(data);
    const file = [...data.files].find(({ type }) => type.startsWith("image/"));
    if (id) {
        const { similar } = await getSimilarImage(id);
        return { vector: similar, preview: uploadedImagePreview(id) };
    }
    if (!file) throw new Error("The dropped file is not an image");
    return prepareFile(file);
}

/** Accepts any format the browser can show. */
async function prepareFile(source: Blob): Promise<SimilarImage> {
    const image = await createImageBitmap(source);
    try {
        const file = await toSmallJpeg(image, MAX_SIZE);
        const { similar } = await postSimilarImage({ file });
        return { vector: similar, preview: drawImage(image, PREVIEW_SIZE).toDataURL("image/jpeg") };
    } finally {
        image.close();
    }
}
