"use client";

import { RefreshCw } from "lucide-react";
import { useTranslations } from "@/contexts/LocaleContext";
import useConversion from "@/hooks/useConversion";

/** Says that the server will convert a file, if it will. */
export default function ConversionLabel({ file, compact }: { file: File; compact?: boolean }) {
    const { t } = useTranslations();
    const conversion = useConversion(file);
    if (!conversion) return null;

    const from = conversion.from.toUpperCase();
    const to = conversion.to.toUpperCase();
    const message = t(conversion.to === "jpg" ? "upload.willConvertPhoto" : "upload.willConvert", { from, to });
    if (compact) return (
        <span title={message} className="top-1 left-1 absolute bg-black/60 px-1 rounded text-[10px] text-white whitespace-nowrap pointer-events-none">
            {from} → {to}
        </span>
    );
    return (
        <p role="status" className="flex items-center gap-2 bg-primary-0/5 px-3 py-2 border border-primary-0/20 rounded-xl text-sm">
            <RefreshCw size={16} className="shrink-0" />
            {message}
        </p>
    );
}
