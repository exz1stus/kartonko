import assert from "node:assert/strict";
import { test } from "node:test";
import { largestInSrcset } from "./srcset.ts";

test("picks the widest image", () => {
    assert.equal(
        largestInSrcset("/a.jpg 320w, /b.jpg 1280w,\n /c.jpg 640w"),
        "/b.jpg",
    );
});

test("picks the highest density, where none means 1x", () => {
    assert.equal(largestInSrcset("a.jpg, b.jpg 2x, c.jpg 1.5x"), "b.jpg");
});

test("keeps commas inside addresses", () => {
    assert.equal(
        largestInSrcset("https://x.y/w_100,h_50/a.jpg 100w, https://x.y/w_900,h_450/a.jpg 900w"),
        "https://x.y/w_900,h_450/a.jpg",
    );
});

test("returns nothing for an empty srcset", () => {
    assert.equal(largestInSrcset(" "), undefined);
});
