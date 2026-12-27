import {
    getBoardBySlug,
    getImagesByQuery,
    listBoardImageIDs,
    listBoardImages,
} from "@/lib/api/generated/server";
import ApiError from "@/lib/api/error";
import { getLoggedUser } from "@/lib/user/user.server";
import { notFound } from "next/navigation";
import BoardDetail from "@/components/Boards/BoardDetail";

export default async function BoardPage({
    params,
}: {
    params: Promise<{ slug: string }>;
}) {
    const { slug } = await params;
    let board;
    try {
        board = await getBoardBySlug(slug);
    } catch (error) {
        if (error instanceof ApiError && error.status === 404) notFound();
        throw error;
    }

    const user = await getLoggedUser();
    // Smart boards choose their images on their own.
    const canAdd =
        !!user && !board.search && (user.id === board.user_id || user.privilege === "Moderator");
    const [initialItems, initialImageIds, initialPickerImages] =
        await Promise.all([
            listBoardImages(board.id, { key: board.slug, limit: 24 }, { cache: "no-store" }),
            canAdd
                ? listBoardImageIDs(board.id, undefined, { cache: "no-store" })
                : Promise.resolve([]),
            canAdd
                ? getImagesByQuery({ limit: 30, library: true }, { cache: "no-store" })
                : Promise.resolve([]),
        ]);

    return (
        <BoardDetail
            initialBoard={board}
            initialItems={initialItems}
            initialImageIds={initialImageIds}
            initialPickerImages={initialPickerImages}
        />
    );
}
