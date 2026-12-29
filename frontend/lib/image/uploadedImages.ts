export const imagesUploadedEvent = "kartonko:images-uploaded";

/** Lets open galleries look for new images at once, instead of waiting for the server to tell. */
export function notifyImagesUploaded() {
    window.dispatchEvent(new Event(imagesUploadedEvent));
}
