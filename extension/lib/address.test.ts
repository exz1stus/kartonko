import assert from "node:assert/strict";
import { test } from "node:test";
import { parseServer, siteOf } from "./address.ts";

test("completes addresses", () => {
    assert.equal(parseServer(" api.example.com/ "), "https://api.example.com");
    assert.equal(parseServer("localhost:3000"), "http://localhost:3000");
    assert.equal(parseServer("http://10.0.0.2:3000/x"), "http://10.0.0.2:3000");
});

test("rejects what is not an address", () => {
    for (const value of ["", "a b", "ftp://example.com"])
        assert.equal(parseServer(value), undefined, value);
});

test("finds the site", () => {
    assert.equal(siteOf("https://api.kartonko.lol"), "https://kartonko.lol");
    assert.equal(siteOf("http://localhost:3000"), "http://localhost");
});
