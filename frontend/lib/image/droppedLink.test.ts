import assert from "node:assert/strict";
import test from "node:test";
import { readDroppedLink } from "./droppedLink";

const own = "https://kartonko.example";
const read = (data: Record<string, string>) => readDroppedLink({ getData: (type) => data[type] ?? "" }, own);

test("an image", () => {
    assert.deepEqual(read({ "text/uri-list": "https://a.example/b.png", "text/html": '<meta charset="utf-8"><img class="x" src="https://a.example/b.png">' }), { image: "https://a.example/b.png" });
    assert.deepEqual(read({ "text/html": "<img data-src='no' src='https://a.example/b.png?x=1&amp;y=2'>" }), { image: "https://a.example/b.png?x=1&y=2" });
    assert.deepEqual(read({ "text/html": "<IMG src=data:image/png;base64,AAAA>" }), { image: "data:image/png;base64,AAAA" });
});

test("an image in a link is from the page of the link", () => {
    assert.deepEqual(
        read({ "text/uri-list": "# comment\r\nhttps://a.example/post/1\r\n", "text/html": '<a href="https://a.example/post/1"><img src="https://cdn.example/b.jpg"></a>' }),
        { image: "https://cdn.example/b.jpg", link: "https://a.example/post/1" },
    );
});

test("a link without an image", () => {
    assert.deepEqual(read({ "text/uri-list": "https://a.example/post/1", "text/html": '<a href="https://a.example/post/1">Post</a>' }), { link: "https://a.example/post/1" });
});

test("nothing that can be uploaded", () => {
    assert.equal(read({}), null);
    assert.equal(read({ "text/uri-list": "javascript:alert(1)", "text/html": '<img src="blob:https://a.example/1">' }), null);
    assert.equal(read({ "text/uri-list": `${own}/image/1`, "text/html": `<img src="${own}/apilocal/image/1/thumb">` }), null);
});
