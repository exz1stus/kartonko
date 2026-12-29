import { addImagesToBoard } from "./addImagesToBoard";
import { UploadAction } from "./uploadIntent";

export async function runUploadAction(action: UploadAction, imageIds: number[]) {
    switch (action.kind) {
        case "add_to_board": {
            const { failed, error } = await addImagesToBoard(action.boardId, imageIds);
            if (failed > 0) throw error;
        }
    }
}
