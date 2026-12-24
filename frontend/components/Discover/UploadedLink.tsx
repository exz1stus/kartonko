"use client";

import Link from "next/link";
import { Check } from "lucide-react";
import { useTranslations } from "@/contexts/LocaleContext";
import { imageIdPath } from "@/lib/image/imagePath";

interface Props {
    imageId: number;
    /** It was saved from here. Otherwise it only looks the same. */
    certain: boolean;
    /** Also shows what it means, instead of only an icon. */
    withText?: boolean;
}

/** Opens the uploaded image. In a card, it also gives the card an outline, see globals.css. */
export default function UploadedLink({ imageId, certain, withText = false }: Props) {
    const { t } = useTranslations();
    const label = t(certain ? "discover.savedImage" : "discover.uploadedImage");
    if (withText) {
        return <Link href={imageIdPath(imageId)} className="inline-flex items-center gap-1 text-green-600 underline"><Check size={14} />{label}</Link>;
    }
    return (
        <Link href={imageIdPath(imageId)} data-uploaded aria-label={label} title={label} className="flex justify-center items-center bg-green-600 shadow-md rounded-full size-8 text-white">
            <Check size={16} />
        </Link>
    );
}
