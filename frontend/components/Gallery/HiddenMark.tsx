"use client";

import { Link2, Lock } from "lucide-react";
import { useTranslations } from "@/contexts/LocaleContext";
import type { AccessVisibility } from "@/lib/api/generated/model";

/** Says that others do not find an image. */
export default function HiddenMark({ visibility }: { visibility: Exclude<AccessVisibility, "public"> }) {
    const { t } = useTranslations();
    const label = t(`visibility.${visibility}`);
    const Icon = visibility === "private" ? Lock : Link2;
    return <span role="img" aria-label={label} title={label} className="flex justify-center items-center bg-surface-0 shadow-md rounded-full size-8"><Icon size={16} /></span>;
}
