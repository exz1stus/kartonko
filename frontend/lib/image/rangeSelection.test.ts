import assert from "node:assert/strict";
import test from "node:test";
import { sweepSelection } from "./rangeSelection";

test("a sweep replaces, adds to or inverts the selection", () => {
    assert.deepEqual(sweepSelection([1, 2], [2, 3], "replace"), [2, 3]);
    assert.deepEqual(sweepSelection([1, 2], [2, 3], "add"), [1, 2, 3]);
    assert.deepEqual(sweepSelection([1, 2], [2, 3], "invert"), [1, 3]);
});

test("shrinking a sweep gives back what was selected before", () => {
    assert.deepEqual(sweepSelection([1, 2], [], "add"), [1, 2]);
    assert.deepEqual(sweepSelection([1, 2], [], "invert"), [1, 2]);
});
