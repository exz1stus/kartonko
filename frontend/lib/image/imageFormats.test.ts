import assert from "node:assert/strict";
import { test } from "node:test";
import { declaredFormat, findConversion } from "./imageFormats";

const bytes = (text: string) => new Blob([Uint8Array.from(text, (char) => char.charCodeAt(0))]);

test("formats are known by MIME type, or by extension if there is no type", () => {
    assert.equal(declaredFormat(new File([], "a", { type: "image/webp" })), "webp");
    assert.equal(declaredFormat(new File([], "IMG_1.HEIC")), "heic");
    assert.equal(declaredFormat(new File([], "a.psd", { type: "application/x-photoshop" })), "psd");
    assert.equal(declaredFormat(new File([], "a.svg", { type: "image/svg+xml" })), undefined);
    assert.equal(declaredFormat(new File([], "notes.txt", { type: "text/plain" })), undefined);
    assert.equal(declaredFormat(new File([], "png")), undefined);
});

test("conversions follow the content, not the name", async () => {
    assert.deepEqual(await findConversion(new File([bytes("RIFF\0\0\0\0WEBPVP8 ")], "photo.jpg", { type: "image/jpeg" })), { from: "webp", to: "jpg" });
    assert.deepEqual(await findConversion(bytes("RIFF\0\0\0\0WEBPVP8X\x0a\0\0\0\x02")), { from: "webp", to: "gif" });
    assert.deepEqual(await findConversion(bytes("\0\0\0\x18ftypavis\0\0\0\0avismif1")), { from: "avif", to: "gif" });
    assert.deepEqual(await findConversion(bytes("\0\0\0\x18ftypmif1\0\0\0\0mif1heic")), { from: "heic", to: "jpg" });
    assert.deepEqual(await findConversion(bytes("BM\0\0")), { from: "bmp", to: "png" });
    assert.equal(await findConversion(bytes("\x89PNG\r\n")), undefined);
    assert.equal(await findConversion(bytes("%PDF-1.4")), undefined);
});
