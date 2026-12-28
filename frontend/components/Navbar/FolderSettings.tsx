"use client";

import { Copy } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { iconButton, secondaryButton } from "@/components/controls";
import { useTranslations } from "@/contexts/LocaleContext";
import { deleteFolderPassword, postFolderPassword } from "@/lib/api/generated/client";
import type { FolderPasswordResponse } from "@/lib/api/generated/model";
import { copyText } from "@/lib/copyText";

function CopyField({ label, value }: { label: string; value: string }) {
    const { t } = useTranslations();
    const copy = async () => {
        if (await copyText(value)) toast.success(t("settings.folder.copied"));
        else toast.error(t("image.copyFailed"));
    };
    return (
        <div className="flex items-center gap-2">
            <dt className="w-24 text-muted-foreground shrink-0">{label}</dt>
            <dd className="flex-1 min-w-0 font-mono text-xs break-all select-all">{value}</dd>
            <button type="button" className={iconButton} aria-label={`${t("settings.folder.copy")}: ${label}`} title={t("settings.folder.copy")} onClick={() => void copy()}>
                <Copy size={16} />
            </button>
        </div>
    );
}

/** The address and password for opening all images in a file manager. */
export default function FolderSettings() {
    const { t } = useTranslations();
    const [created, setCreated] = useState<FolderPasswordResponse | null>(null);
    const [pending, setPending] = useState(false);

    const run = async (action: () => Promise<void>) => {
        setPending(true);
        try {
            await action();
        } catch (error) {
            toast.error(error instanceof Error ? error.message : String(error));
        } finally {
            setPending(false);
        }
    };
    const create = () => run(async () => setCreated(await postFolderPassword()));
    const remove = () => run(async () => {
        await deleteFolderPassword();
        setCreated(null);
        toast.success(t("settings.folder.removed"));
    });

    return (
        <section className="flex flex-col gap-2 text-sm">
            <h3 className="font-medium">{t("settings.folder")}</h3>
            <p className="text-muted-foreground text-xs">{t("settings.folder.help")}</p>
            <dl className="flex flex-col gap-1">
                <CopyField label={t("settings.folder.address")} value={`${process.env.NEXT_PUBLIC_API_ORIGIN}/dav/`} />
                {created && (
                    <>
                        <CopyField label={t("profile.username")} value={created.username} />
                        <CopyField label={t("settings.folder.password")} value={created.password} />
                    </>
                )}
            </dl>
            {created && <p role="status" className="text-xs">{t("settings.folder.once")}</p>}
            <div className="flex flex-wrap gap-2">
                <button type="button" className={secondaryButton} disabled={pending} onClick={() => void create()}>{t("settings.folder.create")}</button>
                <button type="button" className={secondaryButton} disabled={pending} onClick={() => void remove()}>{t("settings.folder.remove")}</button>
            </div>
        </section>
    );
}
