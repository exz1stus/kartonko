"use client";

import { useId } from "react";
import { useTranslations } from "@/contexts/LocaleContext";
import type { AccessVisibility } from "@/lib/api/generated/model";
import { visibilities } from "@/lib/visibility";

interface Props {
    value: AccessVisibility;
    onChange: (visibility: AccessVisibility) => void;
    label?: string;
    disabled?: boolean;
    /** Whether it is about a board, whose images are shared one by one. */
    board?: boolean;
}

/** Chooses who can see something, and says what that means. */
export default function VisibilitySelect({ value, onChange, label, disabled, board }: Props) {
    const { t } = useTranslations();
    const id = useId();
    return (
        <div className="flex flex-col gap-1 text-sm">
            <label htmlFor={id} className="font-medium">{label ?? t("visibility.label")}</label>
            <select id={id} value={value} disabled={disabled} aria-describedby={`${id}-help`} onChange={(event) => onChange(event.target.value as AccessVisibility)} className="px-3 py-2 w-full control-shell">
                {visibilities.map((visibility) => <option key={visibility} value={visibility}>{t(`visibility.${visibility}`)}</option>)}
            </select>
            <p id={`${id}-help`} className="text-muted-foreground text-xs">{t(`visibility.${value}.help`)}{board && value !== "private" && ` ${t("boards.visibilityNote")}`}</p>
        </div>
    );
}
