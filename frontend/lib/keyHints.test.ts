import assert from "node:assert/strict";
import test from "node:test";
import { hintsFor, KeyContext } from "./keyHints";
import en from "../messages/en.json";
import mk from "../messages/mk.json";
import rue from "../messages/rue.json";

const none: KeyContext = { area: null, over: null, typing: null, dragging: null, dialog: false, hasSearch: false, selected: 0, canDelete: false, shift: false, command: false };
const show = (context: Partial<KeyContext>) => hintsFor({ ...none, ...context }).map(({ keys, label }) => `${keys.join("+")} ${label}`);

test("a held key shows only what it changes", () => {
    assert.deepEqual(show({ area: "discover", over: "image", shift: true }), ["shift+right uploadNow", "shift+left range", "shift+drag addArea"]);
    assert.deepEqual(show({ area: "queue", over: "image", command: true, selected: 1 }), ["command+left pick", "command+A selectAll", "command+D clear"]);
});

test("Delete is only shown when it works", () => {
    assert.ok(!show({ area: "gallery", selected: 2 }).includes("Del delete"));
    assert.ok(show({ area: "gallery", selected: 2, canDelete: true }).includes("Del delete"));
    assert.ok(show({ area: "queue", selected: 2, canDelete: true }).includes("Del remove"));
});

test("a field, a dialog and a drag come before the page", () => {
    assert.deepEqual(show({ area: "gallery", typing: "text" }), []);
    assert.deepEqual(show({ area: "gallery", dialog: true }), ["Esc close"]);
    assert.deepEqual(show({ area: "gallery", over: "drop", dragging: "files", shift: true }), ["shift+drag uploadNow"]);
    assert.deepEqual(show({}), []);
});

test("a right click opens the page of an image, except in Discover", () => {
    for (const area of ["gallery", "picker"] as const) assert.deepEqual(show({ area, over: "image" }).slice(0, 2), ["left show", "right openPage"]);
    assert.deepEqual(show({ area: "discover", over: "image" }).slice(0, 2), ["left show", "right addToUpload"]);
});

test("every hint has a text in every language", () => {
    const pick = <K extends keyof KeyContext>(key: K, ...values: KeyContext[K][]) => values.map((value) => ({ [key]: value }));
    let all: Partial<KeyContext>[] = [{ hasSearch: true, canDelete: true }];
    for (const options of [
        pick("area", "gallery", "picker", "discover", "queue"), pick("over", null, "image", "tag", "drop"), pick("typing", null, "search", "tags"),
        pick("dragging", null, "files", "images"), pick("dialog", false, true), pick("selected", 0, 1), pick("shift", false, true), pick("command", false, true),
    ]) all = all.flatMap((context) => options.map((option) => ({ ...context, ...option })));
    const labels = new Set(all.flatMap((context) => hintsFor({ ...none, ...context }).map(({ label }) => `keys.${label}`)));
    for (const messages of [en, mk, rue]) for (const label of labels) assert.ok(label in messages, label);
});
