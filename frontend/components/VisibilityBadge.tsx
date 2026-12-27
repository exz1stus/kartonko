"use client";

import { Globe, Link2, Lock } from "lucide-react";
import { useTranslations } from "@/contexts/LocaleContext";
import type { AccessVisibility } from "@/lib/api/generated/model";

const icons = { private: Lock, unlisted: Link2, public: Globe };

/** Says who can see something. */
export default function VisibilityBadge({ visibility }: { visibility: AccessVisibility }) {
    const { t } = useTranslations();
    const Icon = icons[visibility];
    return (
        <span title={t(`visibility.${visibility}.help`)} className="inline-flex items-center gap-1.5 text-muted-foreground text-sm">
            <Icon size={14} aria-hidden="true" /> {t(`visibility.${visibility}`)}
        </span>
    );
}
