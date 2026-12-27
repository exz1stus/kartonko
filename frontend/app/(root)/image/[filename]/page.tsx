import { notFound } from "next/navigation";
import ImageContent from "@/components/ImageContent";
import ApiError from "@/lib/api/error";
import { getImage, getImageByName } from "@/lib/api/generated/server";

interface Props {
    filename: string;
}

const ImagePage = async ({ params, searchParams }: { params: Promise<Props>; searchParams: Promise<{ id?: string }> }) => {
    const { filename } = await params;
    const { id = "" } = await searchParams;

    let image;
    try {
        image = /^[1-9]\d{0,14}$/.test(id) ? await getImage(Number(id)) : await getImageByName(filename);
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

export default ImagePage;
