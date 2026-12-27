"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import { useTranslations } from "@/contexts/LocaleContext";
import { countDiscoverReviews } from "@/lib/api/generated/client";

export const INBOX_EVENT = "kartonko-inbox-change";

/** Link to the images that wait for a decision, with their number. */
export default function InboxLink() {
    const { t } = useTranslations();
    const pathname = usePathname();
    const [count, setCount] = useState(0);
    useEffect(() => {
        const load = () => void countDiscoverReviews().then((result) => setCount(result.count), (error) => console.error("Could not count the inbox:", error));
        load();
        window.addEventListener(INBOX_EVENT, load);
        return () => window.removeEventListener(INBOX_EVENT, load);
    }, [pathname]);
    return (
        <Link href="/inbox" className="inline-flex items-center gap-1.5">
            {t("nav.inbox")}
            {count > 0 && <span aria-label={t("inbox.count", { count })} className="bg-primary-0 px-1.5 rounded-full text-primary-foreground text-xs tabular-nums leading-5">{count > 99 ? "99+" : count}</span>}
        </Link>
    );
}
