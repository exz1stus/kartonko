// Run with: npx tsx --test lib/gallery/memory.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";
import { forgetAll, recall, remember } from "@/lib/gallery/memory";

test("the entries left last are kept", () => {
    for (let i = 0; i < 20; i++) remember(`${i}`, i);
    remember("0", "again");
    remember("20", 20);
    assert.equal(recall("0"), "again");
    assert.equal(recall("1"), undefined);
    assert.equal(recall("2"), 2);
    remember("2", null);
    assert.equal(recall("2"), undefined);
    forgetAll();
    assert.equal(recall("0"), undefined);
});
