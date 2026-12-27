"use client";

import { useSyncExternalStore } from "react";
import { useTranslations } from "@/contexts/LocaleContext";
import useKeyContext from "@/hooks/useKeyContext";
import { HintKey, hintsFor, isMouse } from "@/lib/keyHints";

/** A mouse with the button to press filled in, and arrows if it has to be dragged. */
function MouseIcon({ action }: { action: "left" | "right" | "drag" }) {
    return (
        <svg viewBox={action === "drag" ? "-6 0 26 18" : "0 0 14 18"} className="h-4 shrink-0" fill="none" stroke="currentColor" strokeWidth={1.25} aria-hidden="true">
            <path fill="currentColor" stroke="none" d={action === "right" ? "M7 1a6 6 0 0 1 6 6v1H7z" : "M7 1a6 6 0 0 0-6 6v1h6z"} />
            <rect x="1" y="1" width="12" height="16" rx="6" />
            <path d="M1 8h12M7 1v7" />
            {action === "drag" && <path strokeLinecap="round" strokeLinejoin="round" d="M-2.5 6.5 -5 9l2.5 2.5M16.5 6.5 19 9l-2.5 2.5" />}
        </svg>
    );
}

const isMac = () => /Mac|iPhone|iPad/.test(navigator.platform);

/** The keys and mouse buttons that do something right now, like in the status bar of Blender. */
export default function KeyHints() {
    const { t } = useTranslations();
    const context = useKeyContext();
    const mac = useSyncExternalStore(() => () => {}, isMac, () => false);
    const names: Record<string, string> = { shift: "Shift", command: mac ? "⌘" : "Ctrl", left: t("keys.left"), right: t("keys.right"), drag: t("keys.drag") };
    const isHeld = (key: HintKey) => (key === "shift" && context.shift) || (key === "command" && context.command);

    return (
        // Not for screen readers, as it changes with every move of the mouse.
        <ul aria-hidden="true" className="flex flex-1 items-center gap-5 min-w-0 h-full overflow-hidden text-muted-foreground text-xs whitespace-nowrap pointer-coarse:hidden select-none">
            {hintsFor(context).map(({ keys, label }) => (
                <li key={`${keys.join()} ${label}`} className="inline-flex items-center gap-1.5 shrink-0">
                    {keys.map((key) => isMouse(key)
                        ? <span key={key} title={names[key]} className="text-foreground"><MouseIcon action={key} /></span>
                        : <kbd key={key} className={`px-1.5 border rounded font-sans text-[11px] leading-[1.125rem] ${isHeld(key) ? "bg-primary-0 border-primary-0 text-primary-foreground" : "border-surface-30 text-foreground"}`}>{names[key] ?? key}</kbd>)}
                    <span>{t(`keys.${label}`)}</span>
                </li>
            ))}
        </ul>
    );
}
