import { notFound } from "next/navigation";
import ImageContent from "@/components/ImageContent";
import ApiError from "@/lib/api/error";
import { getImage } from "@/lib/api/generated/server";

/** Page of an image without a name, and a link that survives renaming. */
const ImageByIdPage = async ({ params }: { params: Promise<{ id: string }> }) => {
    const { id } = await params;
    if (!/^[1-9]\d{0,14}$/.test(id)) notFound();

    let image;
    try {
        image = await getImage(Number(id));
    } catch (error) {
        if (error instanceof ApiError && error.status === 404) notFound();
        throw error;
    }

    return (
        <>
            <title>{image.filename || "kartonko"}</title>
            <ImageContent image={image} />
        </>
    );
};

export default ImageByIdPage;
