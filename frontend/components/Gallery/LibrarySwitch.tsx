"use client";

import Link from "next/link";
import { chip } from "@/components/controls";
import { useTranslations } from "@/contexts/LocaleContext";

/** Switches between the images of everybody and those of the user. */
export default function LibrarySwitch({ library }: { library: boolean }) {
    const { t } = useTranslations();
    return (
        <nav aria-label={t("library.switch")} className="flex gap-1 py-2 pl-4 shrink-0">
            <Link href="/" aria-current={library ? undefined : "page"} className={chip(!library)}>{t("library.everyone")}</Link>
            <Link href="/?view=library" aria-current={library ? "page" : undefined} className={chip(library)}>{t("library.mine")}</Link>
        </nav>
    );
}
