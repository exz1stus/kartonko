import GalleryServer from "@/components/Gallery/GalleryServer";
import { getLoggedUser } from "@/lib/user/user.server";

export default async function Home({ searchParams }: { searchParams: Promise<{ tag?: string; similar?: string; view?: string }> }) {
    const { tag, similar, view } = await searchParams;
    const similarTo = /^[1-9]\d{0,14}$/.test(similar ?? "") ? Number(similar) : undefined;
    // Links to a search look everywhere. Without one, users begin with their own images.
    const user = await getLoggedUser();
    const library = user !== null && !tag && !similarTo && view !== "everyone";
    return (
        <>
            <meta
                name="description"
                content="Те, кому не нравятся слова ХУЙ и ПИЗДА, могут идти нахуй. Остальные пруцца!"
            />
            {/* The key resets the searchbar when only the address changes. */}
            <GalleryServer key={`${library}:${tag ?? ""}:${similarTo ?? ""}`} library={user ? library : undefined} initialFetchSize={40} initialQuery={tag ? { tags: [tag] } : {}} similarTo={similarTo} />
        </>
    );
}
