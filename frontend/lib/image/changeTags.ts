import { getImage, patchImage } from "@/lib/api/generated/client";

/** Changes the tags of images, based on those that they have now. */
export async function changeTags(ids: number[], change: (tags: string[]) => string[], onProgress?: (done: number) => void): Promise<{ changed: number[]; failed: number[] }> {
    const changed: number[] = [];
    const failed: number[] = [];
    for (let offset = 0; offset < ids.length; offset += 4) {
        await Promise.all(ids.slice(offset, offset + 4).map(async (id) => {
            try {
                const { tags } = await getImage(id);
                await patchImage(id, { tags: [...new Set(change(tags ?? []))] });
                changed.push(id);
            } catch (error) {
                console.error(error);
                failed.push(id);
            }
        }));
        onProgress?.(changed.length + failed.length);
    }
    return { changed, failed };
}
