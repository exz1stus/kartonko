"use client";

import { ReactNode, useCallback, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { SlidersHorizontal } from "lucide-react";
import ChipBar from "@/components/ChipBar";
import { chip, secondaryButton } from "@/components/controls";
import { useAuth } from "@/contexts/AuthContext";
import { useTranslations } from "@/contexts/LocaleContext";
import useInfiniteScroll from "@/hooks/useInfiniteScroll";
import { getTags } from "@/lib/api/generated/client";
import { TagResponse } from "@/lib/api/generated/model";
import { tagPath } from "@/lib/image/imagePath";
import ManageTags from "./ManageTags";

interface Props {
    /** Null shows the images of all tags. */
    active: string | null;
    initialTags: TagResponse[];
    pageSize: number;
    children: ReactNode;
}

/** Chooses a tag, above the gallery with its images. */
export default function TagsView({ active, initialTags, pageSize, children }: Props) {
    const { t } = useTranslations();
    const { user } = useAuth();
    const router = useRouter();
    const [managing, setManaging] = useState(false);
    const fetchPage = useCallback((prefix: string, cursor: number, limit: number) => getTags({ prefix, cursor, limit }), []);
    const { items, reachedEnd, error, retry, refresh, sentinelRef } = useInfiniteScroll({
        fetchFn: fetchPage, query: "", requestSize: pageSize, initRequestSize: pageSize,
        initialItems: initialTags, initialReachedEnd: initialTags.length < pageSize,
    });

    const tagChip = (name: string, count?: number) => (
        <Link key={name} href={tagPath(name)} title={name} aria-current={name === active ? "page" : undefined} className={chip(name === active)}>
            <span className="max-w-48 truncate">{name}</span>
            {count !== undefined && <span className="opacity-70 text-xs tabular-nums">{count}</span>}
        </Link>
    );

    return (
        <div className="flex flex-col h-full">
            <title>{`${active ?? t("nav.tags")} | kartonko`}</title>
            <ChipBar
                label={t("nav.tags")}
                first={<Link href="/tags" aria-current={active === null ? "page" : undefined} className={chip(active === null)}><span className="font-medium">{t("tags.all")}</span></Link>}
                action={(
                    <button type="button" aria-label={t(user ? "tags.manage" : "common.search")} title={t(user ? "tags.manage" : "common.search")} onClick={() => setManaging(true)} className={secondaryButton}>
                        <SlidersHorizontal size={16} /><span className="hidden sm:inline">{t(user ? "tags.manage" : "common.search")}</span>
                    </button>
                )}
            >
                {/* It may be far down the list, which is not loaded yet. */}
                {active !== null && !items.some(({ name }) => name === active) && tagChip(active)}
                {items.map((tag) => tagChip(tag.name, tag.image_count))}
                {error && <button type="button" onClick={retry} className="text-red-500 text-sm underline shrink-0">{t("common.retry")}</button>}
                {!reachedEnd && !error && <div ref={sentinelRef} className="w-1 h-1 shrink-0" />}
            </ChipBar>
            <div className="flex-1 min-h-0">{children}</div>
            {managing && (
                <ManageTags
                    onClose={() => setManaging(false)}
                    onChanged={(from, to) => {
                        refresh();
                        if (from !== null && from === active) router.replace(to === null ? "/tags" : tagPath(to));
                    }}
                />
            )}
        </div>
    );
}
