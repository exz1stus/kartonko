"use client";

import { ArrowUp } from "lucide-react";
import { useTranslations } from "@/contexts/LocaleContext";

/** Leads to images that wait at the top while the user is scrolled down. */
export default function ShowNewButton({ count, onClick }: { count: number; onClick: () => void }) {
    const { t } = useTranslations();
    if (count === 0) return null;
    return (
        <button
            type="button"
            onClick={onClick}
            className="top-3 left-1/2 absolute inline-flex items-center gap-1 bg-surface-0 hover:bg-surface-20 shadow-lg px-4 py-2 border border-surface-30 rounded-full text-sm whitespace-nowrap transition-colors -translate-x-1/2 cursor-pointer"
        >
            <ArrowUp size={16} />{t("discover.showNew", { count })}
        </button>
    );
}
