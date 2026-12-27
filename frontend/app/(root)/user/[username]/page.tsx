import { notFound } from "next/navigation";
import GalleryServer from "@/components/Gallery/GalleryServer";
import ProfileHeader from "@/components/ProfileHeader";
import ProfileSidebar from "@/components/ProfileSidebar";
import Scrollbar from "@/components/template/Scrollbar";
import ApiError from "@/lib/api/error";
import { getUserByName, listBoards, listUploaders } from "@/lib/api/generated/server";
import { UserDataResponse } from "@/lib/api/generated/model";
import { isModerator } from "@/lib/user/user";
import { getLoggedUser } from "@/lib/user/user.server";

const BOARD_LIMIT = 100;
const UPLOADER_LIMIT = 100;

/** The API only counts images in its list of uploaders, searched by name. */
async function countImages(user: UserDataResponse): Promise<number | undefined> {
    const uploaders = await listUploaders({ prefix: user.username, limit: UPLOADER_LIMIT });
    const count = uploaders.find(({ id }) => id === user.id)?.image_count;
    // Users without images are not listed.
    return count ?? (uploaders.length < UPLOADER_LIMIT ? 0 : undefined);
}

const UserPage = async ({ params, searchParams }: { params: Promise<{ username: string }>; searchParams: Promise<{ hidden?: string }> }) => {
    const { username } = await params;

    let user;
    try {
        user = await getUserByName(username);
    } catch (error) {
        if (error instanceof ApiError && error.status === 404) notFound();
        throw error;
    }

    const [loggedUser, imageCount, boards] = await Promise.all([
        getLoggedUser(),
        countImages(user).catch(() => undefined),
        listBoards({ user_id: user.id, limit: BOARD_LIMIT }).catch(() => []),
    ]);
    const hidden = loggedUser?.id === user.id ? (await searchParams).hidden === "1" : undefined;
    const canEdit = loggedUser !== null && (isModerator(loggedUser) || loggedUser.id === user.id);

    return (
        <>
            <title>{user.username}</title>
            <Scrollbar className="overflow-x-hidden">
                <div className="mx-auto border-surface-20 xl:border-x max-w-6xl min-h-full glass">
                    <ProfileHeader key={user.id} user={user} canEdit={canEdit} />
                    <div className="gap-6 grid lg:grid-cols-[minmax(0,1fr)_16rem] p-4 sm:p-6">
                        <ProfileSidebar
                            joinedAt={user.joined_at}
                            imageCount={imageCount}
                            boards={boards}
                            moreBoards={boards.length === BOARD_LIMIT}
                        />
                        <section className="border border-surface-20 rounded-xl min-w-0">
                            <GalleryServer
                                key={`${user.id}:${hidden}`}
                                hidden={hidden}
                                initialFetchSize={50}
                                initialQuery={{ user_id: user.id }}
                                embedded
                            />
                        </section>
                    </div>
                </div>
            </Scrollbar>
        </>
    );
};

export default UserPage;
