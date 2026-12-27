// Run with: npx tsx --test lib/searchLanguage.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";
import { suggestResolutions } from "@/lib/resolution";
import {
    activeTerm,
    addFilter,
    completeTerm,
    continuesFilter,
    describeQuery,
    extractFilters,
    filterLabel,
    formatFilter,
    fromQuery,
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
    assert.deepEqual(search("prefix:pinterest_ semantic:old_man"), { prefix: "pinterest_", semantic: "old man" });
    assert.deepEqual(search("red tag:cat hat TAG:dog user:Alice.B"), {
        text: "red hat",
        tags: ["cat", "dog"],
        username: "Alice.B",
    });
});

test("quotes keep spaces and underscores", () => {
    assert.deepEqual(search('semantic:"old_man, sad" x'), { semantic: "old_man, sad", text: "x" });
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
    assert.equal(suggestKeys(at("")).length, 9);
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

test("operators are sent as an expression", () => {
    for (const [input, filter] of [
        ["!user:alice", "!user:alice"],
        ["tag:!cat", "!tag:cat"],
        ["!!tag:cat|dog", "tag:cat|dog"],
        ["tag:cat|dog&sad", "tag:cat|dog&sad"],
        ["tag:cat,Дог", "tag:cat&dog"],
        ["!tag:cat|dog", "!tag:cat|dog"],
        ["tag:(cat|dog)&!sad", "tag:(cat|dog)&!sad"],
        ["tag:a|b&user:c", "(tag:a|b)&user:c"],
        ["(tag:cat | user:bob) !prefix:pin_", "tag:cat|user:bob !prefix:pin_"],
        ["!(tag:cat user:bob)", "!(tag:cat&user:bob)"],
        ["semantic:old_man|\"a|b\"", 'semantic:"old man"|"a|b"'],
        ["(tag:cat|", "tag:cat"],
        ["board:my-cats", "board:my-cats"],
        ['!board:"My cats!"|Старі_Діди', "!board:my-cats|старі-діди"],
        ["board:a board:b", "board:a board:b"],
        ["format:JPEG", "format:jpg"],
        ["format:jpg format:.PNG", "format:png"],
        ["!format:gif|png", "!format:gif|png"],
        ["resolution:1920×1080", "resolution:1920x1080"],
        ['resolution:"Full HD"&<4K', "resolution:fullhd&<4k"],
        ["resolution:>=hd resolution:<4k", "resolution:>=hd resolution:<4k"],
    ]) {
        const query = search(input);
        const { tags, ...rest } = query;
        assert.deepEqual(tags ? { filter: `tag:${tags}` } : rest, { filter }, input);
        // Reading the expression back gives the same one.
        assert.deepEqual(toQuery(fromQuery(query).filters, at("")), query, input);
    }
});

test("operators in plain text stay text", () => {
    for (const text of ["wow! (50%) a|b & c", "!important (really)", "cat, dog", "hello (tag)"])
        assert.deepEqual(search(text), { text });
    assert.deepEqual(search("red !tag:cat hat"), { text: "red hat", filter: "!tag:cat" });
});

test("the value at the caret is completed", () => {
    assert.deepEqual(activeTerm(at("tag:cat|do")), { key: "tag", value: "do" });
    assert.deepEqual(activeTerm(at("tag:cat|")), { key: "tag", value: "" });
    assert.deepEqual(activeTerm(at("(tag:cat | user:Bo")), { key: "user", value: "Bo" });
    assert.equal(activeTerm(at("!tag:cat ")), undefined);

    const done = completeTerm(at("red !tag:cat|do"), "dog");
    assert.deepEqual([done.filters.map((filter) => formatFilter(filter)), done.draft.value], [["!tag:cat|dog"], "red "]);
    const open = completeTerm(at("(tag:cat | user:bo"), "bob");
    assert.deepEqual(open, { filters: [], draft: at("(tag:cat | user:bob") });
});

test("spaces inside parentheses do not finish a filter", () => {
    assert.deepEqual(extractFilters(at("(tag:cat ")).filters, []);
    assert.deepEqual(extractFilters(at("(tag:cat us")), { filters: [], draft: at("(tag:cat us") });
    assert.deepEqual(toQuery([], at("(tag:cat us")), {});
    assert.deepEqual(extractFilters(at("tag:cat | ")).filters, []);
    assert.deepEqual(suggestKeys(at("(tag:cat | us")), ["user"]);
    assert.deepEqual(suggestKeys(at("tag:us")), []);
    assert.equal(extractFilters(at("(tag:cat user:bob) ")).filters.length, 1);
});

test("unfinished negated prefixes apply while typing", () => {
    assert.deepEqual(toQuery([], at("!prefix:pin")), { filter: "!prefix:pin" });
    assert.deepEqual(toQuery([], at("!tag:do")), {});
});

test("filter names are suggested after operators", () => {
    assert.equal(suggestKeys(at("!")).length, 9);
    assert.deepEqual(suggestKeys(at("red (!us")), ["user"]);
    assert.deepEqual(insertKey(at("red (!us"), "user"), at("red (!user:"));
    assert.deepEqual(suggestKeys(at("wow!")), []);
});

test("chips show a label and can be continued", () => {
    const [negated] = extractFilters(at("!tag:cat|dog"), true).filters;
    const [mixed] = extractFilters(at("tag:cat|user:bob"), true).filters;
    assert.deepEqual(filterLabel(negated), { label: "!tag:", value: "cat|dog" });
    assert.deepEqual(filterLabel(mixed), { label: "", value: "tag:cat|user:bob" });
    assert.deepEqual(filterLabel({ key: "semantic", value: "old man" }), { label: "semantic:", value: "old man" });
    assert.ok(continuesFilter(negated, ","));
    assert.ok(!continuesFilter(mixed, ","));
    assert.ok(!continuesFilter(undefined, "|"));
});

test("resolutions are suggested by name and by number", () => {
    const values = (typed: string) => suggestResolutions(typed).map(({ value }) => value);
    assert.deepEqual(values(""), ["hd", "fhd", "2k", "4k", "8k"]);
    assert.deepEqual(values("qhd"), ["2k"]);
    assert.deepEqual(values("full"), ["fhd"]);
    assert.deepEqual(values("1080p"), ["1080p", "fhd"]);
    assert.deepEqual(values("<h"), ["<hd"]);
    assert.deepEqual(values("1920x1080"), ["1920x1080"]);
    assert.deepEqual(values("big"), []);
});

test("source and visibility are part of the expression", () => {
    assert.deepEqual(search("source:Telegram visibility:PRIVATE"), { filter: "source:Telegram visibility:private" });
    assert.deepEqual(search('source:"my feed" visibility:public visibility:private'), { filter: 'source:"my feed" visibility:private' });
    assert.deepEqual(search("tag:cat !source:rss"), { tags: ["cat"], filter: "!source:rss" });
});

test("a query is described the way it is typed", () => {
    for (const text of ["", "tag:cat old man", 'prefix:pin_ user:bob source:"my feed"', "!tag:cat|dog"])
        assert.deepEqual(search(describeQuery(search(text))), search(text));
    assert.equal(describeQuery({ tags: ["cat"], text: "old man" }), "tag:cat old man");
});
