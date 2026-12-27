import { addImagesToBoard } from "./addImagesToBoard";
import { UploadAction } from "./uploadIntent";

export async function runUploadAction(action: UploadAction, imageId: number) {
    switch (action.kind) {
        case "add_to_board": {
            const { failed, error } = await addImagesToBoard(action.boardId, [imageId]);
            if (failed > 0) throw error;
        }
    }
}
