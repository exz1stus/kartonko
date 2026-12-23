import { declaredFormat } from "./imageFormats";

/**
 * Folders hold more than images, so other files are left out without an error.
 * Hidden ones too: macOS stores "._photo.jpg" next to "photo.jpg".
 */
const isFolderImage = (file: File, path: string) =>
    declaredFormat(file) !== undefined && !path.split("/").some((part) => part.startsWith("."));

/** Images from an `<input webkitdirectory>`, including subfolders. */
export function pickedFolderImages(files: File[]): File[] {
    // The first part is the picked folder itself, which may be hidden on purpose.
    return files.filter((file) => isFolderImage(file, file.webkitRelativePath.split("/").slice(1).join("/")));
}

const entryFile = (entry: FileSystemFileEntry) =>
    new Promise<File>((resolve, reject) => entry.file(resolve, reject));

async function directoryEntries(directory: FileSystemDirectoryEntry): Promise<FileSystemEntry[]> {
    const reader = directory.createReader();
    const entries: FileSystemEntry[] = [];
    // Chrome returns at most 100 entries at a time, and an empty list at the end.
    for (;;) {
        const batch = await new Promise<FileSystemEntry[]>((resolve, reject) => reader.readEntries(resolve, reject));
        if (batch.length === 0) return entries;
        entries.push(...batch);
    }
}

async function directoryImages(directory: FileSystemDirectoryEntry): Promise<File[]> {
    const images: File[] = [];
    for (const entry of await directoryEntries(directory)) {
        if (entry.name.startsWith(".")) continue;
        if (entry.isDirectory) {
            images.push(...await directoryImages(entry as FileSystemDirectoryEntry));
        } else {
            const file = await entryFile(entry as FileSystemFileEntry);
            if (isFolderImage(file, file.name)) images.push(file);
        }
    }
    return images;
}

/**
 * Dropped files, with every folder replaced by the images in it.
 * Call it directly in the drop handler: the browser clears `data` afterwards.
 */
export function readDroppedFiles(data: DataTransfer): Promise<File[]> {
    const dropped = Array.from(data.items)
        .filter((item) => item.kind === "file")
        .map((item) => ({ entry: item.webkitGetAsEntry?.(), file: item.getAsFile() }));
    return Promise.all(dropped.map(async ({ entry, file }) => {
        if (entry?.isDirectory) return directoryImages(entry as FileSystemDirectoryEntry);
        return file ? [file] : [];
    })).then((files) => files.flat());
}
