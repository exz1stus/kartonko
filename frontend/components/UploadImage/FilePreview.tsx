"use client";

import { useState } from "react";
import { FileImage } from "lucide-react";
import { useTranslations } from "@/contexts/LocaleContext";
import { formatLabel } from "@/lib/image/imageFormats";

interface Props {
    file: File;
    url: string;
    alt: string;
    className?: string;
    /** Leaves out the explanation where there is no room for it. */
    compact?: boolean;
    onWheel?: React.WheelEventHandler<HTMLElement>;
}

/** Shows an image that is not uploaded yet, or its format if the browser cannot show it. */
export default function FilePreview({ file, url, alt, className, compact, onWheel }: Props) {
    const { t } = useTranslations();
    const [failedUrl, setFailedUrl] = useState<string>();

    if (failedUrl === url) return (
        <div className="flex flex-col justify-center items-center gap-2 p-2 w-full h-full text-muted-foreground text-center" onWheel={onWheel}>
            <FileImage size={compact ? 20 : 48} />
            <span className="font-medium text-xs uppercase">{formatLabel(file)}</span>
            {!compact && <span className="text-sm">{t("upload.noPreview")}</span>}
        </div>
    );
    return (
        // eslint-disable-next-line @next/next/no-img-element
        <img src={url} alt={alt} className={className} draggable={false} onWheel={onWheel} onError={() => setFailedUrl(url)} />
    );
}
