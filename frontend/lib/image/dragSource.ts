import { GALLERY_IMAGES_MIME } from "./galleryDrag";

let fromHere = false;

if (typeof window !== "undefined") {
    // Only drags that begin on this page have these events.
    window.addEventListener("dragstart", () => { fromHere = true; }, { capture: true });
    for (const type of ["dragend", "pointermove"]) window.addEventListener(type, () => { fromHere = false; }, { capture: true, passive: true });
}

/**
 * What is dragged over the page: images of a gallery, or something to upload.
 * That can be files, or an image or link of another website.
 */
export function draggedKind(data: DataTransfer | null): "images" | "files" | null {
    if (!data) return null;
    if (data.types.includes(GALLERY_IMAGES_MIME)) return "images";
    if (fromHere) return null;
    return data.types.includes("Files") || data.types.includes("text/uri-list") ? "files" : null;
}
