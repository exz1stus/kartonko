import assert from "node:assert/strict";
import test from "node:test";
import { mergeNewest } from "./newest";

const list = (...ids: number[]) => ids.map((id) => ({ id }));
const merge = (current: number[], page: number[], limit = 3) => {
    const merged = mergeNewest(list(...current), list(...page), limit);
    return merged && [merged.items.map(({ id }) => id), merged.added, merged.reachedEnd];
};

test("new items come first and older ones stay", () => {
    assert.deepEqual(merge([5, 4, 3, 2, 1], [6, 5, 4]), [[6, 5, 4, 3, 2, 1], 1, undefined]);
    assert.deepEqual(merge([5, 4, 3, 2], [5, 4, 3]), [[5, 4, 3, 2], 0, undefined]);
});

test("deleted items leave", () => {
    assert.deepEqual(merge([5, 4, 3, 2, 1], [5, 3, 2]), [[5, 3, 2, 1], 0, undefined]);
    // More may follow after what was known.
    assert.deepEqual(merge([5, 4, 3], [5, 3, 2]), [[5, 3, 2], 0, false]);
    assert.deepEqual(merge([5, 4], []), [[], 0, true]);
});

test("a short page is the whole list", () => {
    assert.deepEqual(merge([], [1]), [[1], 1, true]);
    assert.deepEqual(merge([2, 1], [2]), [[2], 0, true]);
});

test("a page of only new items leaves a gap", () => {
    assert.equal(merge([1], [5, 4, 3]), null);
    assert.deepEqual(merge([], [5, 4, 3]), [[5, 4, 3], 3, false]);
});

test("unchanged items are the same objects", () => {
    const current = [{ id: 2, name: "a" }, { id: 1, name: "b" }];
    const { items } = mergeNewest(current, [{ id: 2, name: "a" }, { id: 1, name: "c" }], 9)!;
    assert.equal(items[0], current[0]);
    assert.deepEqual(items[1], { id: 1, name: "c" });
});
