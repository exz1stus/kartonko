import { postBoardImage } from "@/lib/api/generated/client";
import ApiError from "@/lib/api/error";
import { BoardItemResponse } from "@/lib/api/generated/model";

export const boardImagesAddedEvent = "kartonko:board-images-added";

export interface BoardImagesAdded {
    boardId: number;
    items: BoardItemResponse[];
}

/** Adds images to a board. If the page of that board is open, it shows them. */
export async function addImagesToBoard(boardId: number, imageIds: number[]): Promise<{
    added: BoardItemResponse[];
    already: number;
    failed: number;
    error?: unknown;
}> {
    const ids = [...new Set(imageIds)];
    const added: BoardItemResponse[] = [];
    let already = 0;
    let failed = 0;
    let error: unknown;
    for (let offset = 0; offset < ids.length; offset += 4) {
        const results = await Promise.allSettled(ids.slice(offset, offset + 4).map((id) =>
            postBoardImage(boardId, { image_id: id })));
        for (const result of results) {
            if (result.status === "fulfilled") added.push(result.value);
            else if (result.reason instanceof ApiError && result.reason.status === 409) already++;
            else {
                failed++;
                error = result.reason;
            }
        }
    }
    if (added.length > 0) window.dispatchEvent(new CustomEvent<BoardImagesAdded>(boardImagesAddedEvent, { detail: { boardId, items: added } }));
    return { added, already, failed, error };
}
