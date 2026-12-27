"use client";

import { usePathname, useRouter } from "next/navigation";
import { Eye, EyeOff } from "lucide-react";
import { chip } from "@/components/controls";
import { useTranslations } from "@/contexts/LocaleContext";

/** Shows what others do not see in this gallery. It is in the address, so going back to it works. */
export default function HiddenSwitch({ hidden }: { hidden: boolean }) {
    const { t } = useTranslations();
    const router = useRouter();
    const pathname = usePathname();
    return (
        <button type="button" aria-pressed={hidden} onClick={() => router.replace(hidden ? pathname : `${pathname}?hidden=1`, { scroll: false })} className={`ml-4 my-2 ${chip(hidden)}`}>
            {hidden ? <Eye size={16} /> : <EyeOff size={16} />}{t("profile.showHidden")}
        </button>
    );
}
