"use client";

import Link from "next/link";
import { useTranslations } from "@/contexts/LocaleContext";

const option = (active: boolean) =>
    `rounded-md px-3 py-1.5 text-sm transition-colors ${active ? "bg-surface-0 font-medium shadow-sm" : "text-muted-foreground hover:text-foreground"}`;

/** Switches between the images of the user and those of everybody. */
export default function LibrarySwitch({ library }: { library: boolean }) {
    const { t } = useTranslations();
    return (
        <nav aria-label={t("library.switch")} className="flex gap-1 bg-surface-10 ml-4 p-1 rounded-lg shrink-0">
            <Link href="/" aria-current={library ? "page" : undefined} className={option(library)}>{t("library.mine")}</Link>
            <Link href="/?view=everyone" aria-current={library ? undefined : "page"} className={option(!library)}>{t("library.everyone")}</Link>
        </nav>
    );
}
