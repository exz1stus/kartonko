import assert from "node:assert/strict";
import { test } from "node:test";
import { pickedFolderImages, readDroppedFiles } from "./folderFiles";

const file = (name: string, type: string, path = name) =>
    Object.defineProperty(new File(["x"], name, { type }), "webkitRelativePath", { value: path });

const fileEntry = (entry: File) =>
    ({ name: entry.name, isDirectory: false, file: (resolve: (file: File) => void) => resolve(entry) });

/** Returns its entries in batches of 100 like Chrome. */
const directoryEntry = (name: string, entries: { name: string }[]) => ({
    name,
    isDirectory: true,
    createReader: () => {
        let read = 0;
        return { readEntries: (resolve: (batch: unknown[]) => void) => resolve(entries.slice(read, read += 100)) };
    },
});

const dropped = (items: { entry: unknown; file: File | null }[]) => ({
    items: items.map(({ entry, file }) => ({ kind: "file", webkitGetAsEntry: () => entry, getAsFile: () => file })),
}) as unknown as DataTransfer;

test("a picked folder keeps only visible images", () => {
    const files = [
        file("a.png", "image/png", ".hidden/a.png"),
        file("b.jpg", "image/jpeg", ".hidden/sub/b.jpg"),
        file("notes.txt", "text/plain", ".hidden/notes.txt"),
        file("unknown", "", ".hidden/unknown"),
        file("._a.png", "image/png", ".hidden/._a.png"),
        file("c.png", "image/png", ".hidden/.thumbnails/c.png"),
    ];
    assert.deepEqual(pickedFolderImages(files).map(({ name }) => name), ["a.png", "b.jpg"]);
});

test("a dropped folder is read completely, with subfolders", async () => {
    const many = Array.from({ length: 250 }, (_, i) => fileEntry(file(`${i}.png`, "image/png")));
    const folder = directoryEntry("folder", [
        ...many,
        fileEntry(file("notes.txt", "text/plain")),
        directoryEntry("sub", [fileEntry(file("deep.gif", "image/gif"))]),
        directoryEntry(".git", [fileEntry(file("hidden.png", "image/png"))]),
    ]);
    const names = (await readDroppedFiles(dropped([{ entry: folder, file: null }]))).map(({ name }) => name);
    assert.equal(names.length, 251);
    assert.ok(names.includes("deep.gif"));
});

test("files dropped directly are not filtered, so unsupported ones are reported", async () => {
    const text = file("notes.txt", "text/plain");
    assert.deepEqual(await readDroppedFiles(dropped([{ entry: fileEntry(text), file: text }])), [text]);
});
