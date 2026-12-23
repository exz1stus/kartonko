"use client";

import DuplicateComparison from "@/components/UploadImage/DuplicateComparison";
import { useDialog } from "@/contexts/AlertDialogContext";
import { useTranslations } from "@/contexts/LocaleContext";
import { ImageDuplicate } from "@/lib/api/generated/model";

/** Returns a function that asks whether a file or address is a different image. */
export default function useDuplicateDialog() {
    const openDialog = useDialog();
    const { t } = useTranslations();

    return (image: File | string, duplicates: ImageDuplicate[]): Promise<boolean> =>
        openDialog(t("upload.similarQuestion"), {
            title: t("upload.similarTitle"),
            confirmText: t("upload.notDuplicate"),
            cancelText: t("upload.isDuplicate"),
            content: <DuplicateComparison image={image} duplicates={duplicates} />,
        });
}
