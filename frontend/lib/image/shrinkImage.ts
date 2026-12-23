/** Draws an image on a canvas whose longer side is at most maxSize. */
export function drawImage(image: ImageBitmap, maxSize: number): HTMLCanvasElement {
    const scale = Math.min(1, maxSize / Math.max(image.width, image.height));
    const canvas = document.createElement("canvas");
    canvas.width = Math.max(1, Math.round(image.width * scale));
    canvas.height = Math.max(1, Math.round(image.height * scale));
    const context = canvas.getContext("2d")!;
    context.fillStyle = "white"; // JPEG has no transparency.
    context.fillRect(0, 0, canvas.width, canvas.height);
    context.drawImage(image, 0, 0, canvas.width, canvas.height);
    return canvas;
}

/** Converts an image to a small JPEG, for requests that only look at it. */
export function toSmallJpeg(image: ImageBitmap, maxSize: number): Promise<Blob> {
    return new Promise((resolve, reject) =>
        drawImage(image, maxSize).toBlob(
            (blob) => (blob ? resolve(blob) : reject(new Error("Could not convert image"))),
            "image/jpeg",
            0.9,
        ),
    );
}
