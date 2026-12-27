import assert from "node:assert/strict";
import test from "node:test";
import { takeBatch } from "./uploadBatches";

const MB = 1024 * 1024;
const items = (...sizes: number[]) => sizes.map((size) => ({ file: { size: size * MB } }));

test("a batch has up to 12 files and 32 MB", () => {
    assert.equal(takeBatch(items(...Array(20).fill(1))).length, 12);
    assert.equal(takeBatch(items(...Array(20).fill(1)), 12).length, 8);
    assert.equal(takeBatch(items(16, 16, 1)).length, 2);
    assert.equal(takeBatch(items(40, 1)).length, 1, "a large file is sent alone");
    assert.equal(takeBatch(items(1), 1).length, 0);
});
