// Run with: npx tsx --test lib/discover/feed.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";
import { DiscoverItem, DiscoverPage } from "@/lib/api/generated/model";
import { applyPage, cursorsOf, Feed, LATEST, mergeFeeds } from "@/lib/discover/feed";

const at = (minute: number) => new Date(Date.UTC(2026, 0, 1, 0, minute)).toISOString();
/** An item whose ID is also the minute it was posted. */
const item = (id: number, caption = ""): DiscoverItem =>
    ({ id: String(id), caption, posted_at: at(id), url: "", width: 1, height: 1, version: "" });
const page = (since: number, until: number, items: DiscoverItem[], before = String(since)): DiscoverPage =>
    ({ items, before, since: at(since), until: at(until) });
const ids = (feed: Feed | null) => feed?.items.map((entry) => entry.id).join(" ");
const load = (...pages: [string, DiscoverPage][]) =>
    pages.reduce<Feed | null>((feed, [cursor, next]) => applyPage(feed, cursor, next), null)!;

const newest = page(20, 24, [item(24), item(22), item(20)]);
const older = page(10, 18, [item(18), item(10)]);

test("older pages are added at the end", () => {
    const feed = load([LATEST, newest], ["20", older]);
    assert.equal(ids(feed), "24 22 20 18 10");
    assert.equal(feed.next, "10");
    assert.equal(load([LATEST, page(1, 2, [item(1)], "")]).next, null);
});

test("new, edited and deleted posts show in the newest page", () => {
    const feed = load([LATEST, newest], ["20", older], [LATEST, page(20, 25, [item(25), item(24, "edited"), item(20)])]);
    assert.equal(ids(feed), "25 24 20 18 10");
    assert.equal(feed.items[1].caption, "edited");
    assert.equal(feed.next, "10");
});

test("the newest post can be deleted", () => {
    assert.equal(ids(load([LATEST, newest], [LATEST, page(18, 22, [item(22), item(20), item(18)])])), "22 20 18");
});

test("posts that leave the newest page are kept and can still be refreshed", () => {
    const feed = load([LATEST, newest], ["20", older], [LATEST, page(22, 26, [item(26), item(24), item(22)])]);
    assert.equal(ids(feed), "26 24 22 20 18 10");
    assert.deepEqual(cursorsOf(feed, ["26", "20"]), ["22"]);
    assert.equal(ids(applyPage(feed, "22", page(10, 18, [item(18), item(10)]))), "26 24 22 20 18 10");
});

test("deleted posts disappear from older pages", () => {
    const feed = load([LATEST, newest], ["20", older]);
    assert.deepEqual(cursorsOf(feed, ["24", "18", "10"]), ["20"]);
    assert.equal(ids(applyPage(feed, "20", page(8, 10, [item(10), item(8)]))), "24 22 20 10 8");
    assert.equal(applyPage(feed, "20", page(8, 10, []))!.next, "10");
});

test("the feed starts again if too much was missed", () => {
    const feed = load([LATEST, newest], ["20", older], [LATEST, page(40, 44, [item(44), item(40)])]);
    assert.equal(ids(feed), "44 40");
    assert.equal(feed.next, "40");
    assert.deepEqual(Object.keys(feed.pages), [LATEST]);
});

test("posts without images still connect the pages", () => {
    const feed = load([LATEST, newest], [LATEST, page(24, 40, [item(40)])]);
    assert.equal(ids(feed), "40 22 20");
});

test("an album stays in order", () => {
    const album = [10, 9].map((id) => ({ ...item(id), posted_at: at(1) }));
    assert.equal(ids(load([LATEST, page(1, 1, album)])), "9 10");
});

test("sources are merged as far as all of them are loaded", () => {
    const show = (feeds: [number, Feed][]) => {
        const { items, nextSource } = mergeFeeds(new Map(feeds));
        return [items.map(({ sourceId, item }) => `${sourceId}:${item.id}`).join(" "), nextSource];
    };
    const busy = load([LATEST, newest]);
    const quiet = load([LATEST, page(5, 21, [item(21), item(12), item(5)])]);
    assert.deepEqual(show([[1, busy], [2, quiet]]), ["1:24 1:22 2:21 1:20", 1]);
    const further = applyPage(busy, "20", older)!;
    assert.deepEqual(show([[1, further], [2, quiet]]), ["1:24 1:22 2:21 1:20 1:18 2:12 1:10", 1]);
    const ended = load([LATEST, page(20, 24, [item(24)], "")]);
    assert.deepEqual(show([[1, ended], [2, quiet]]), ["1:24 2:21 2:12 2:5", 2]);
    assert.deepEqual(show([]), ["", null]);
});
