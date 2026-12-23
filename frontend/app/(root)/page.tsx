import GalleryServer from "@/components/Gallery/GalleryServer";

export default async function Home({ searchParams }: { searchParams: Promise<{ tag?: string; similar?: string }> }) {
    const { tag, similar } = await searchParams;
    const similarTo = /^[1-9]\d{0,14}$/.test(similar ?? "") ? Number(similar) : undefined;
    return (
        <>
            <meta
                name="description"
                content="Те, кому не нравятся слова ХУЙ и ПИЗДА, могут идти нахуй. Остальные пруцца!"
            />
            {/* The key resets the searchbar when only the address changes. */}
            <GalleryServer key={`${tag ?? ""}:${similarTo ?? ""}`} initialFetchSize={40} initialQuery={tag ? { tags: [tag] } : {}} similarTo={similarTo} />
        </>
    );
}
