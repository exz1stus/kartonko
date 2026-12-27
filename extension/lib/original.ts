export type Size = { width: number; height: number };

/** Tells if two images have the same shape, as a preview and its original do. */
export function sameShape(a: Size, b: Size): boolean {
    const ratio = (a.width * b.height) / (a.height * b.width);
    // Small previews are rounded to whole pixels.
    return ratio > 0.95 && ratio < 1.05;
}

export function isLarger(a: Size, b: Size): boolean {
    return a.width * a.height > b.width * b.height;
}

/** Tells if an attribute of a page looks like the address of an image. */
export function isImageAddress(value: string): boolean {
    return /^\S+\.(jpe?g|png|gif|webp|avif|bmp|tiff?|heic|jxl)([?#]\S*)?$/i.test(
        value,
    );
}
