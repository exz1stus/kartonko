import { notFound } from "next/navigation";
import ImageContent from "@/components/ImageContent";
import ApiError from "@/lib/api/error";
import { getImageByName } from "@/lib/api/generated/server";

interface Props {
    filename: string;
}

const ImagePage = async ({ params }: { params: Promise<Props> }) => {
    const { filename } = await params;

    let image;
    try {
        image = await getImageByName(filename);
    } catch (error) {
        if (error instanceof ApiError && error.status === 404) notFound();
        throw error;
    }

    return (
        <>
            <title>{image.filename}</title>
            <ImageContent image={image} />
        </>
    );
};

export default ImagePage;
