/** The post in a source that a file is from. */
export interface FileOrigin {
    sourceId: number;
    itemId: string;
}

/** Files have no place for this, and get lost of anything added to them when they are renamed. */
const origins = new WeakMap<File, FileOrigin>();

export const setFileOrigin = (file: File, origin: FileOrigin) => void origins.set(file, origin);
export const fileOrigin = (file: File) => origins.get(file);
