import { postImageDuplicates } from "@/lib/api/generated/client";
import { ImageDuplicate } from "@/lib/api/generated/model";
import { toSmallJpeg } from "./shrinkImage";

/** The server compares images in a lower resolution than this. */
const MAX_SIZE = 1024;

/** Finds uploaded images that a file may be a copy of, best match first. */
export async function findDuplicates(file: Blob): Promise<ImageDuplicate[]> {
    let image: ImageBitmap;
    try {
        image = await createImageBitmap(file);
    } catch {
        // The browser cannot read the format, but the server may.
        return postImageDuplicates({ file });
    }
    try {
        return await postImageDuplicates({ file: await toSmallJpeg(image, MAX_SIZE) });
    } finally {
        image.close();
    }
}
