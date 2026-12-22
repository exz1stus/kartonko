"use client";

import { useTranslations } from "@/contexts/LocaleContext";

const labelKeys = {
    tags: "image.tags",
    resolution: "image.resolution",
    format: "image.format",
    details: "image.details",
    noTags: "image.noTags",
} as const;

export default function ImageMetadataLabels({ kind }: { kind: keyof typeof labelKeys }) {
    const { t } = useTranslations();
    return <>{t(labelKeys[kind])}</>;
}
