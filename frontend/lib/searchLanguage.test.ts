// Run with: npx tsx --test lib/searchLanguage.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";
import {
    addFilter,
    extractFilters,
    formatFilter,
    insertKey,
    suggestKeys,
    toQuery,
    type Draft,
    type Filter,
} from "@/lib/searchLanguage";

const at = (value: string, caret = value.length): Draft => ({ value, caret });
const search = (value: string) => {
    const { filters, draft } = extractFilters(at(value), true);
    return toQuery(filters.reduce(addFilter, [] as Filter[]), draft);
};

test("plain text keeps every symbol", () => {
    for (const text of ["old man, smiling! (50%) #1", "старий Дід", "a_b", 'say "hi"', "re:zero", "https://a.b/c?d=e"])
        assert.deepEqual(search(text), { text });
});

test("filters combine with text", () => {
    assert.deepEqual(search("prefix:pinterest_ semantic:old_man"), { prefix: "pinterest_", text: "old man" });
    assert.deepEqual(search("red tag:cat hat TAG:dog user:Alice.B"), {
        text: "red hat",
        tags: ["cat", "dog"],
        username: "Alice.B",
    });
});

test("quotes keep spaces and underscores", () => {
    assert.deepEqual(search('semantic:"old_man, sad" x'), { text: "old_man, sad x" });
    assert.deepEqual(search('tag:"Old Man"'), { tags: ["old_man"] });
});

test("prefix and tag are sanitized", () => {
    assert.deepEqual(search("prefix:Кот-1 tag:Дог!"), { prefix: "kot1", tags: ["dog"] });
});

test("last prefix and user win, tags do not repeat", () => {
    assert.deepEqual(search("prefix:a prefix:b user:x user:y tag:c tag:c"), { prefix: "b", username: "y", tags: ["c"] });
});

test("filters without a value are ignored", () => {
    assert.deepEqual(search("cat tag: prefix:"), { text: "cat" });
    assert.deepEqual(search("tag:!!!"), {});
});

test("a filter is finished once the caret leaves it", () => {
    assert.deepEqual(extractFilters(at("tag:cat")).filters, []);
    assert.deepEqual(extractFilters(at('tag:"old ma')).filters, []);
    assert.deepEqual(extractFilters(at("tag:cat ")), { filters: [{ key: "tag", value: "cat" }], draft: at("") });
    assert.deepEqual(extractFilters(at("tag:cat red hat", 8)), {
        filters: [{ key: "tag", value: "cat" }],
        draft: at("red hat", 0),
    });
});

test("only an unfinished prefix applies while typing", () => {
    assert.deepEqual(toQuery([], at("cat prefix:pin")), { text: "cat", prefix: "pin" });
    assert.deepEqual(toQuery([], at("cat tag:do")), { text: "cat" });
    assert.deepEqual(toQuery([], at('cat semantic:"old ma')), { text: "cat" });
});

test("filter names are suggested and inserted at the caret", () => {
    assert.equal(suggestKeys(at("")).length, 4);
    assert.deepEqual(suggestKeys(at("red pr")), ["prefix"]);
    assert.deepEqual(suggestKeys(at("red ")), []);
    assert.deepEqual(insertKey(at("red pr"), "prefix"), at("red prefix:"));
});

test("formatted filters parse back", () => {
    for (const filter of [
        { key: "semantic", value: "old man" },
        { key: "semantic", value: "a_b" },
        { key: "prefix", value: "pinterest_" },
    ] as Filter[])
        assert.deepEqual(extractFilters(at(formatFilter(filter)), true).filters, [filter]);
});
