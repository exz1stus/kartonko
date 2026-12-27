"use server";
import { ImageMetadata } from "@/lib/api/generated/model";
import Gallery from "./Gallery";
import { SearchQuery } from "./ImageSearch";
import { getImagesByQuery, getSimilarImage } from "@/lib/api/generated/server";
import { withoutHidden } from "@/lib/query";
import { SimilarImage, uploadedImagePreview } from "@/lib/image/similar";

interface Props {
    initialFetchSize?: number;
    initialQuery?: SearchQuery;
    /** ID of an image to start a search by image with. */
    similarTo?: number;
    /** Whether to show private and unlisted images of the user too. Leave it out to offer no choice. */
    hidden?: boolean;
    /** Shows only images with this tag, whatever the user searches for. */
    tag?: string;
    /** Scroll with the page around it instead of on its own. */
    embedded?: boolean;
}

const INITIAL_QUERY: SearchQuery = {};

const GalleryServer = async ({
    initialFetchSize = 50,
    initialQuery = INITIAL_QUERY,
    similarTo,
    hidden,
    tag,
    embedded,
}: Props) => {
    const fetchImages = async (
        intialFetchSize: number,
        initialQuery: SearchQuery,
    ) => {
        const response = await getImagesByQuery(
            {
                ...(hidden ? initialQuery : withoutHidden(initialQuery)),
                tags: tag ? [tag] : initialQuery.tags,
                limit: intialFetchSize,
            },
            { cache: "no-store" },
        );

        console.log(
            `server intial fetching cursor ${0} limit ${intialFetchSize}`,
        );
        return response;
    };

    let similar: SimilarImage | "failed" | undefined;
    if (similarTo) {
        try {
            const { similar: vector } = await getSimilarImage(similarTo);
            similar = { vector, preview: uploadedImagePreview(similarTo) };
            initialQuery = { ...initialQuery, similar: vector };
        } catch (error) {
            console.error("Error preparing similar images:", error);
            similar = "failed";
        }
    }

    let images: ImageMetadata[] = [];
    let initReachedEnd = false;
    if (initialFetchSize > 0) {
        try {
            images = await fetchImages(initialFetchSize, initialQuery);
            initReachedEnd = images.length < initialFetchSize;
        } catch (error) {
            console.error("Error fetching images:", error);
            images = [];
        }
    }

    return (
        <Gallery
            initialImages={images}
            initReachedEnd={initReachedEnd}
            initialQuery={initialQuery}
            initialSimilar={similar}
            hidden={hidden}
            tag={tag}
            embedded={embedded}
        />
    );
};

export default GalleryServer;
