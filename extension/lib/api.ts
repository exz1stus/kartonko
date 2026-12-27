export type UploadResult =
    | { status: "saved" | "exists" | "similar"; id: number }
    | { status: "login" }
    | { status: "name-taken" };

export type User = { id: number; username: string; picture_url: string };
export type Board = { id: number; name: string; search?: unknown };

type Duplicate = { image: { id: number }; certain: boolean };

/** The server cannot take anything now, but may later. */
export class TryLaterError extends Error {}

async function request(server: string, path: string, init?: RequestInit) {
    const response = await fetch(server + path, {
        ...init,
        credentials: "include",
    }).catch(() => {
        throw new TryLaterError("The server cannot be reached.");
    });
    // The proxies in front of the API answer with these while it is down.
    if (/^(50[234]|52\d|530)$/.test(String(response.status))) {
        throw new TryLaterError("The server cannot be reached.");
    }
    return response;
}

function postJSON(server: string, path: string, body: unknown) {
    return request(server, path, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body),
    });
}

/** Returns nothing if nobody is logged in. */
export async function getMe(server: string): Promise<User | undefined> {
    const response = await request(server, "/user/me", {
        signal: AbortSignal.timeout(10_000),
    });
    if (response.status === 401) return undefined;
    if (!response.ok) throw new Error(`It answered with ${response.status}.`);
    return response.json();
}

/** Returns the boards of a user that images can be added to. */
export async function getBoards(
    server: string,
    userId: number,
): Promise<Board[]> {
    const boards: Board[] = [];
    for (;;) {
        const response = await request(
            server,
            `/board?user_id=${userId}&cursor=${boards.length}&limit=50`,
        );
        if (!response.ok) throw new Error(`It answered with ${response.status}.`);
        const page: Board[] = await response.json();
        boards.push(...page);
        // Smart boards collect their images by themselves.
        if (page.length < 50) return boards.filter(({ search }) => !search);
    }
}

export async function uploadImage(
    server: string,
    image: Blob,
    tags: string[],
    name: string,
): Promise<UploadResult> {
    // An upload can only use existing tags. Those that exist are refused here.
    if (tags.length > 0) await postJSON(server, "/tags/batch", { names: tags });

    const body = new FormData();
    body.append("file", image, "image");
    if (name) body.append("name", name);
    for (const tag of tags) body.append("tags", tag);

    const response = await request(server, "/image", { method: "POST", body });
    if (response.status === 401) return { status: "login" };

    // The proxies in front of the API answer with HTML.
    const data = await response.json().catch(() => ({}));
    if (response.ok) return { status: "saved", id: data.id };

    const duplicates: Duplicate[] = data.duplicates ?? [];
    const match = duplicates.find(({ certain }) => certain) ?? duplicates[0];
    if (match) {
        return {
            status: match.certain ? "exists" : "similar",
            id: match.image.id,
        };
    }
    if (data.error?.includes("name already exists")) {
        return { status: "name-taken" };
    }
    if (response.status === 429) {
        throw new TryLaterError(data.error ?? "Too many uploads.");
    }
    throw new Error(data.error ?? `Kartonko answered with ${response.status}.`);
}

/** Returns if the image is on the board now. */
export async function addToBoard(
    server: string,
    boardId: number,
    imageId: number,
): Promise<boolean> {
    try {
        const response = await postJSON(server, `/board/${boardId}/image`, {
            image_id: imageId,
        });
        return response.ok || response.status === 409;
    } catch {
        return false;
    }
}
