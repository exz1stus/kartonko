export type UploadResult =
    | { status: "saved" | "exists" | "similar"; id: number }
    | { status: "login" }
    | { status: "name-taken" };

export type User = { id: number; username: string; picture_url: string };
export type Board = { id: number; name: string; search?: unknown };

type Duplicate = { image: { id: number }; certain: boolean };

/** The server cannot take anything now, but may later. */
export class TryLaterError extends Error {
    /** "unreachable" and "limit" are about all images, "broken" may be about one. */
    reason: "unreachable" | "broken" | "limit";

    constructor(reason: TryLaterError["reason"], message: string) {
        super(message);
        this.reason = reason;
    }
}

async function request(server: string, path: string, init?: RequestInit) {
    const { host } = new URL(server);
    const unreachable = () =>
        new TryLaterError("unreachable", `${host} is not responding.`);

    const response = await fetch(server + path, {
        ...init,
        credentials: "include",
    }).catch(() => {
        throw unreachable();
    });
    if (response.status < 500) return response;
    // The API answers with JSON, the proxies in front of it with a page.
    const type = response.headers.get("content-type") ?? "";
    if (!type.includes("json")) throw unreachable();
    throw new TryLaterError(
        "broken",
        `${host} has a problem right now (error ${response.status}).`,
    );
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
    const user = await response.json().catch(() => undefined);
    if (!response.ok || !user?.username) {
        throw new TryLaterError(
            "broken",
            `${new URL(server).host} does not seem to be a Kartonko server.`,
        );
    }
    return user;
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
        throw new TryLaterError(
            "limit",
            "You reached the upload limit of 50 images per hour.",
        );
    }
    throw new Error(explainRefusal(response.status, data.error ?? "", image));
}

function explainRefusal(status: number, error: string, image: Blob): string {
    if (status === 413) {
        const size = Math.ceil(image.size / 1024 / 1024);
        return `The image is too large for the server (${size} MB).`;
    }
    if (error.includes("unsupported format")) {
        const type = image.type ? ` (${image.type})` : "";
        return `Kartonko cannot read this kind of file${type}.`;
    }
    if (error.includes("hash already exists")) {
        return "This exact image is already on Kartonko.";
    }
    if (status === 403) return "Your account is not allowed to upload images.";
    return `The server refused the image: ${error || "no reason given"} (error ${status}).`;
}

/** Returns why the image is not on the board, or nothing if it is. */
export async function addToBoard(
    server: string,
    boardId: number,
    imageId: number,
): Promise<string | undefined> {
    try {
        const response = await postJSON(server, `/board/${boardId}/image`, {
            image_id: imageId,
        });
        // It answers with 409 if the image is there already.
        if (response.ok || response.status === 409) return undefined;
        if (response.status === 404) return "The board does not exist anymore.";
        if (response.status === 403) return "The board belongs to someone else.";
        return `The server refused it (error ${response.status}).`;
    } catch (error) {
        return error instanceof Error ? error.message : String(error);
    }
}
