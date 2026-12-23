export type UploadAction = {
    kind: "add_to_board";
    boardId: number;
    boardName: string;
};

export interface UploadIntent {
    tags?: string[];
    actions?: UploadAction[];
    /** Do not leave the page when the image already exists. */
    stayOnPage?: boolean;
    /** Never leave the page. A message links to the upload page instead. */
    background?: boolean;
}

export const uploadActionKey = (action: UploadAction) =>
    `${action.kind}:${action.boardId}`;

export const mergeUploadActions = (first: UploadAction[], second: UploadAction[]) =>
    [...new Map([...first, ...second].map((action) => [uploadActionKey(action), action])).values()];
