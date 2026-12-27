"use client";

import { useCallback, useMemo, useState } from "react";
import Link from "next/link";
import { Search, SlidersHorizontal } from "lucide-react";
import { useDebounce } from "use-debounce";
import { chip, secondaryButton } from "@/components/controls";
import Scrollbar from "@/components/template/Scrollbar";
import { useAuth } from "@/contexts/AuthContext";
import { useTranslations } from "@/contexts/LocaleContext";
import useInfiniteScroll from "@/hooks/useInfiniteScroll";
import { getTags } from "@/lib/api/generated/client";
import { TagResponse } from "@/lib/api/generated/model";
import { tagPath } from "@/lib/image/imagePath";
import ManageTags from "./ManageTags";

type Sort = "name" | "popular";

interface Props {
    sort: Sort;
    initialTags: TagResponse[];
    pageSize: number;
}

/** Such as 1.2K. */
const compact = new Intl.NumberFormat("en", { notation: "compact" });

/** What starts with a digit or a sign is together. */
const letterOf = (name: string) => {
    const first = [...name][0]?.toUpperCase() ?? "#";
    return /\p{L}/u.test(first) ? first : "#";
};

/** All tags with their number of images. A tag opens its gallery. */
export default function TagList({ sort, initialTags, pageSize }: Props) {
    const { t } = useTranslations();
    const { user } = useAuth();
    const [managing, setManaging] = useState(false);
    const [search, setSearch] = useState("");
    const [prefix] = useDebounce(search.trim(), 250);
    const fetchPage = useCallback((prefix: string, cursor: number, limit: number) => getTags({ prefix, sort, cursor, limit }), [sort]);
    const { items, loading, reachedEnd, error, retry, refresh, sentinelRef } = useInfiniteScroll({
        fetchFn: fetchPage, query: prefix, requestSize: pageSize, initRequestSize: pageSize,
        initialItems: initialTags, initialReachedEnd: initialTags.length < pageSize,
    });
    const groups = useMemo(() => {
        const groups = new Map<string, TagResponse[]>();
        for (const tag of items) {
            const letter = sort === "name" ? letterOf(tag.name) : "";
            const group = groups.get(letter);
            if (group) group.push(tag);
            else groups.set(letter, [tag]);
        }
        return [...groups];
    }, [items, sort]);

    const sortLink = (value: Sort, label: string) => (
        <Link href={value === "name" ? "/tags" : `/tags?sort=${value}`} replace aria-current={sort === value ? "page" : undefined} className={chip(sort === value)}>{label}</Link>
    );

    return (
        <Scrollbar className="h-full overflow-x-hidden">
            <title>{`${t("nav.tags")} | kartonko`}</title>
            <div className="space-y-6 mx-auto px-4 sm:px-8 py-6 max-w-6xl">
                <header className="flex flex-wrap items-center gap-2">
                    <h1 className="mr-auto font-semibold text-3xl">{t("nav.tags")}</h1>
                    <nav aria-label={t("nav.tags")} className="flex gap-1">{sortLink("name", t("tags.byName"))}{sortLink("popular", t("tags.popular"))}</nav>
                    {user && <button type="button" onClick={() => setManaging(true)} className={secondaryButton}><SlidersHorizontal size={16} />{t("tags.manage")}</button>}
                </header>
                <label className="flex items-center gap-2 px-3 rounded-xl control-shell">
                    <Search size={18} aria-hidden="true" />
                    <input type="search" value={search} onChange={(event) => setSearch(event.target.value)} placeholder={t("tags.search")} aria-label={t("tags.search")} className="py-3 outline-none w-full min-w-0" />
                </label>
                {groups.map(([letter, tags]) => (
                    <section key={letter} aria-label={letter || undefined}>
                        {letter && <h2 className="mb-2 font-semibold text-muted-foreground text-lg">{letter}</h2>}
                        <ul className="flex flex-wrap gap-2">
                            {tags.map((tag) => <li key={tag.id} className="max-w-full"><TagPill tag={tag} /></li>)}
                        </ul>
                    </section>
                ))}
                <div role={error ? "alert" : "status"} className="text-muted-foreground text-center">
                    {error ? <span className="text-red-500">{error} <button type="button" onClick={retry} className="underline">{t("common.retry")}</button></span>
                        : loading ? t("tags.loading")
                        : items.length === 0 && t(prefix ? "tags.noResults" : "tags.empty")}
                </div>
                {!reachedEnd && !error && <div ref={sentinelRef} className="h-1" />}
            </div>
            {managing && <ManageTags onClose={() => setManaging(false)} onChanged={refresh} />}
        </Scrollbar>
    );
}

function TagPill({ tag }: { tag: TagResponse }) {
    const { t } = useTranslations();
    return (
        <Link href={tagPath(tag.name)} title={`${tag.name}: ${t("tags.count", { count: tag.image_count })}`} className={`group inline-flex rounded-md max-w-full overflow-hidden text-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${tag.image_count === 0 ? "opacity-60" : ""}`}>
            <span className="bg-surface-20 group-hover:bg-primary-0 px-2.5 py-1 min-w-0 font-medium group-hover:text-primary-foreground truncate transition-colors">{tag.name}</span>
            <span className="bg-surface-30 px-2 py-1 tabular-nums shrink-0">{compact.format(tag.image_count)}</span>
        </Link>
    );
}
