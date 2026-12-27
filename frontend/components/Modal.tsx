"use client";

import { ReactNode } from "react";
import { X } from "lucide-react";
import { Dialog } from "radix-ui";
import { useTranslations } from "@/contexts/LocaleContext";
import { iconButton } from "./controls";

/** Settings of a page. Unlike a native dialog, it does not cover questions and messages. */
export default function Modal({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
    const { t } = useTranslations();
    return (
        <Dialog.Root open onOpenChange={(open) => { if (!open) onClose(); }}>
            <Dialog.Portal>
                <Dialog.Overlay className="z-50 fixed inset-0 bg-black/70" />
                <Dialog.Content aria-describedby={undefined} className="top-1/2 left-1/2 z-50 fixed flex flex-col bg-surface-0 border border-surface-20 rounded-2xl w-[min(34rem,95vw)] max-h-[88dvh] overflow-hidden text-foreground -translate-x-1/2 -translate-y-1/2">
                    <header className="flex items-center gap-2 px-4 border-surface-20 border-b h-14 shrink-0">
                        <Dialog.Title className="min-w-0 font-medium truncate">{title}</Dialog.Title>
                        <Dialog.Close aria-label={t("discover.close")} title={t("discover.close")} className={`-mr-1 ml-auto ${iconButton}`}><X size={18} /></Dialog.Close>
                    </header>
                    <div className="flex-1 p-4 min-h-0 overflow-y-auto overscroll-contain [scrollbar-width:thin]">{children}</div>
                </Dialog.Content>
            </Dialog.Portal>
        </Dialog.Root>
    );
}
