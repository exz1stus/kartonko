import GalleryServer from "@/components/Gallery/GalleryServer";
import TagHeader from "@/components/Tags/TagHeader";
import TagList from "@/components/Tags/TagList";
import { getTags } from "@/lib/api/generated/server";

const TAG_PAGE = 100;

/** All tags, or the gallery of one. */
export default async function TagsPage({ searchParams }: { searchParams: Promise<{ tag?: string; sort?: string }> }) {
    const { tag, sort: wanted } = await searchParams;
    if (tag) {
        // Other tags can start the same, but come later.
        const found = await getTags({ prefix: tag, sort: "name", limit: 20 }, { cache: "no-store" }).catch(() => []);
        return (
            <div className="flex flex-col h-full">
                <TagHeader name={tag} count={found.find(({ name }) => name === tag)?.image_count} />
                <div className="flex-1 min-h-0"><GalleryServer key={tag} initialFetchSize={40} tag={tag} /></div>
            </div>
        );
    }
    const sort = wanted === "popular" ? "popular" : "name";
    const tags = await getTags({ prefix: "", sort, limit: TAG_PAGE }, { cache: "no-store" }).catch(() => []);
    return <TagList key={sort} sort={sort} initialTags={tags} pageSize={TAG_PAGE} />;
}
