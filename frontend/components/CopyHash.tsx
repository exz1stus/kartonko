"use client";

import { Copy } from "lucide-react";
import { toast } from "sonner";
import { useTranslations } from "@/contexts/LocaleContext";
import { copyText } from "@/lib/copyText";

export default function CopyHash({ hash }: { hash: string }) {
    const { t } = useTranslations();
    const copy = async () => {
        if (await copyText(hash)) toast.success(t("image.hashCopied"));
        else toast.error(t("image.copyFailed"));
    };
    return (
        <button
            type="button"
            onClick={() => void copy()}
            title={hash}
            aria-label={t("image.copyHash")}
            className="inline-flex items-center gap-1.5 font-mono hover:underline"
        >
            {hash.slice(0, 12)}… <Copy size={14} aria-hidden="true" />
        </button>
    );
}
