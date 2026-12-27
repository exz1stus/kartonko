import { notFound } from "next/navigation";
import ImageContent from "@/components/ImageContent";
import ApiError from "@/lib/api/error";
import { getImageByHash } from "@/lib/api/generated/server";

/** Page of an unlisted image. Who has this address can see it. */
const ImageByHashPage = async ({ params }: { params: Promise<{ hash: string }> }) => {
    const { hash } = await params;
    if (!/^[0-9a-f]{64}$/.test(hash)) notFound();

    let image;
    try {
        image = await getImageByHash(hash);
    } catch (error) {
        if (error instanceof ApiError && error.status === 404) notFound();
        throw error;
    }

    return (
        <>
            <title>{image.filename || "kartonko"}</title>
            {image.visibility === "unlisted" && <meta name="robots" content="noindex" />}
            <ImageContent image={image} />
        </>
    );
};

export default ImageByHashPage;
