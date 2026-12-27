export const SITE = "https://kartonko.lol";
const API = "https://api.kartonko.lol";

export type UploadResult =
    | { status: "saved"; id: number }
    | { status: "exists" | "similar"; id: number }
    | { status: "login" };

type Duplicate = { image: { id: number }; certain: boolean };

export async function uploadImage(image: Blob): Promise<UploadResult> {
    const body = new FormData();
    body.append("file", image, "image");

    const response = await fetch(`${API}/image`, {
        method: "POST",
        body,
        credentials: "include",
    });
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
    throw new Error(data.error ?? `Kartonko answered with ${response.status}.`);
}
