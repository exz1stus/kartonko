"use client";

import { useTranslations } from "@/contexts/LocaleContext";
import FilePreview from "./FilePreview";
import useObjectUrl from "@/hooks/useObjectUrl";
import { ImageDuplicate } from "@/lib/api/generated/model";
import { imagePath } from "@/lib/image/imagePath";

interface Props {
    /** A file, or the address of one. */
    image: File | string;
    /** Best match first. */
    duplicates: ImageDuplicate[];
}

const frame = "flex justify-center items-center bg-black/20 border border-surface-20 rounded-lg h-[40vh] overflow-hidden";
const picture = "max-w-full max-h-full object-contain";

/** Shows a new image next to the uploaded ones it looks like. */
export default function DuplicateComparison({ image, duplicates }: Props) {
    const { t } = useTranslations();
    const url = useObjectUrl(typeof image === "string" ? undefined : image);
    const [best, ...others] = duplicates;

    return (
        <div className="space-y-3">
            <div className="gap-3 grid grid-cols-2 text-sm">
                <figure className="space-y-1 min-w-0">
                    <div className={frame}>
                        {typeof image === "string"
                            // eslint-disable-next-line @next/next/no-img-element
                            ? <img src={image} alt="" className={picture} />
                            : url && <FilePreview file={image} url={url} alt={image.name} className={picture} />}
                    </div>
                    <figcaption className="truncate">{t("upload.yourImage")}</figcaption>
                </figure>
                <figure className="space-y-1 min-w-0">
                    <a href={imagePath(best.image)} target="_blank" rel="noreferrer" className={frame}>
                        {/* eslint-disable-next-line @next/next/no-img-element */}
                        <img src={`/apilocal/image/${best.image.id}/raw`} alt={best.image.filename} className={picture} />
                    </a>
                    <figcaption className="truncate">
                        {t("upload.existingImage", { percent: Math.round(best.score * 100) })}
                    </figcaption>
                </figure>
            </div>
            {others.length > 0 && (
                <div className="space-y-1 text-sm">
                    <span>{t("upload.alsoSimilar")}</span>
                    <div className="flex gap-2 overflow-x-auto">
                        {others.map(({ image }) => (
                            <a key={image.id} href={imagePath(image)} target="_blank" rel="noreferrer" className="shrink-0">
                                {/* eslint-disable-next-line @next/next/no-img-element */}
                                <img src={`/apilocal/image/${image.id}/thumb`} alt={image.filename} className="rounded-md h-16" />
                            </a>
                        ))}
                    </div>
                </div>
            )}
        </div>
    );
}
