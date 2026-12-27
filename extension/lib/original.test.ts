import assert from "node:assert/strict";
import { test } from "node:test";
import { isImageAddress, sameShape } from "./original.ts";

test("compares shapes, not sizes", () => {
    assert.ok(sameShape({ width: 250, height: 140 }, { width: 1280, height: 720 }));
    assert.ok(!sameShape({ width: 250, height: 250 }, { width: 1280, height: 720 }));
});

test("recognizes addresses of images", () => {
    for (const value of ["/pr/src/1/2.jpg", "https://x.y/a.PNG?w=1", "a.webp"])
        assert.ok(isImageAddress(value), value);
    for (const value of ["my cat.jpg", "/thread/1.html", "2", "x.webm"])
        assert.ok(!isImageAddress(value), value);
});
