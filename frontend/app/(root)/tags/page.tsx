import GalleryServer from "@/components/Gallery/GalleryServer";
import TagsView from "@/components/Tags/TagsView";
import { getTags } from "@/lib/api/generated/server";

const TAG_PAGE = 40;

export default async function TagsPage({ searchParams }: { searchParams: Promise<{ tag?: string }> }) {
    const { tag } = await searchParams;
    const tags = await getTags({ prefix: "", limit: TAG_PAGE }, { cache: "no-store" }).catch(() => []);
    return (
        <TagsView active={tag || null} initialTags={tags} pageSize={TAG_PAGE}>
            <GalleryServer key={tag ?? ""} initialFetchSize={40} tag={tag || undefined} />
        </TagsView>
    );
}
