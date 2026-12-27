"use client";

import { ReactNode, useEffect, useRef } from "react";
import { X } from "lucide-react";
import { useTranslations } from "@/contexts/LocaleContext";
import { iconButton } from "./controls";

interface Props {
    label: string;
    src: string;
    alt: string;
    width: number;
    height: number;
    /** Below the image. */
    text?: ReactNode;
    /** Where it is from. */
    details: ReactNode;
    actions: ReactNode;
    onClose: () => void;
}

/** Shows an image of a gallery large, without leaving the gallery. */
export default function PreviewDialog({ label, src, alt, width, height, text, details, actions, onClose }: Props) {
    const { t } = useTranslations();
    const dialogRef = useRef<HTMLDialogElement>(null);

    useEffect(() => dialogRef.current?.showModal(), []);

    return (
        <dialog
            ref={dialogRef}
            aria-label={label}
            onClose={onClose}
            onClick={(event) => event.target === dialogRef.current && onClose()}
            className="bg-surface-0 backdrop:bg-black/70 m-auto border border-surface-20 rounded-2xl max-w-[min(56rem,95vw)] text-foreground"
        >
            <div className="flex flex-col gap-4 p-4">
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img src={src} alt={alt} width={width} height={height} className="mx-auto rounded-lg w-auto max-w-full h-auto max-h-[70vh] object-contain" />
                {text}
                <div className="flex flex-wrap items-center gap-x-4 gap-y-3 text-sm">
                    {details}
                    <div className="flex flex-wrap items-center gap-2 ml-auto">
                        {actions}
                        <button type="button" autoFocus aria-label={t("discover.close")} title={t("discover.close")} onClick={onClose} className={iconButton}><X size={18} /></button>
                    </div>
                </div>
            </div>
        </dialog>
    );
}
