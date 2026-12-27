import assert from "node:assert/strict";
import test from "node:test";
import { forgetUploadSession, recallUploadSession, rememberUploadSession } from "./uploadSession";

const stored = new Map<string, string>();
globalThis.sessionStorage = {
    getItem: (key: string) => stored.get(key) ?? null,
    setItem: (key: string, value: string) => void stored.set(key, value),
    removeItem: (key: string) => void stored.delete(key),
} as Storage;

test("a session is only used by its user and before it ends", () => {
    assert.equal(recallUploadSession(7, 0), null);
    rememberUploadSession("7.3600.abc");
    assert.equal(recallUploadSession(7, 0), "7.3600.abc");
    assert.equal(recallUploadSession(8, 0), null);
    assert.equal(recallUploadSession(7, 3_599_000), null);
    rememberUploadSession("broken");
    assert.equal(recallUploadSession(7, 0), null);
    forgetUploadSession();
    assert.equal(recallUploadSession(7, 0), null);
});
