/** Address of an image page. Images without a name are addressed by ID. */
export function imagePath(image: { id: number; filename: string }): string {
    return image.filename
        ? `/image/${encodeURIComponent(image.filename)}`
        : imageIdPath(image.id);
}

export const imageIdPath = (id: number) => `/image/id/${id}`;
