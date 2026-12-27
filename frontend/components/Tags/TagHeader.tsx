"use client";

import Link from "next/link";
import { ArrowLeft, Images } from "lucide-react";
import { bar, chip } from "@/components/controls";
import { useTranslations } from "@/contexts/LocaleContext";

/** Says which tag the gallery below is about. */
export default function TagHeader({ name, count }: { name: string; count?: number }) {
    const { t } = useTranslations();
    return (
        <div className={bar}>
            <title>{`${name} | kartonko`}</title>
            <Link href="/tags" aria-label={t("nav.tags")} title={t("nav.tags")} className={chip(false)}><ArrowLeft size={16} /><span className="hidden sm:inline">{t("nav.tags")}</span></Link>
            <h1 className="pl-3 border-surface-20 border-l min-w-0 font-medium truncate">{name}</h1>
            {count !== undefined && <span title={t("tags.count", { count })} className="inline-flex items-center gap-1 text-muted-foreground text-sm tabular-nums shrink-0"><Images size={16} aria-hidden="true" />{count}</span>}
        </div>
    );
}
