"use client";
import { useRouter, usePathname } from "next/navigation";
import useUploadStore from "./useUploadStore";
import { toast } from "sonner";
import ProgressBarToast from "@/components/ProgressBarToast";
import {
    checkForHashes,
    sanitizeFormats,
    sanitizeNames,
} from "@/lib/image/uploadPreprocessing";
import { UploadIntent } from "@/lib/image/uploadIntent";
import { runUploadAction } from "@/lib/image/runUploadAction";
import { mergeUploadActions } from "@/lib/image/uploadIntent";
import { findDuplicates } from "@/lib/image/duplicates";
import { trackUploadCheck } from "@/lib/image/uploadChecks";
import { imagePath } from "@/lib/image/imagePath";
import { ImageDuplicate } from "@/lib/api/generated/model";
import { useAuth } from "@/contexts/AuthContext";
import { useTranslations } from "@/contexts/LocaleContext";
import useDuplicateDialog from "./useDuplicateDialog";

const usePreUpload = () => {
    const hasFile = useUploadStore((state) => state.hasFile);
    const addFiles = useUploadStore((state) => state.addFiles);
    const router = useRouter();
    const pathname = usePathname();
    const { user } = useAuth();
    const { t } = useTranslations();
    const confirmDifferent = useDuplicateDialog();

    const handleDroppedFiles = async (files: File[], intent: UploadIntent = {}) => {
        const effectiveIntent = {
            ...intent,
            actions: mergeUploadActions(useUploadStore.getState().commonActions, intent.actions ?? []),
        };
        const sanitized = sanitizeNames(sanitizeFormats(files));
        if (sanitized.length === 0) {
            toast.error("No supported image files found");
            return;
        }
        const seen = new Set<string>();
        const unique = sanitized.filter((file) => {
            const key = `${file.name}:${file.size}:${file.lastModified}`;
            if (hasFile(file) || seen.has(key)) return false;
            seen.add(key);
            return true;
        });
        const queued = sanitized.filter((file) => hasFile(file));
        if (queued.some((file) => useUploadStore.getState().items.some((item) =>
            item.uploadedImageId && item.file.name === file.name && item.file.size === file.size &&
            (effectiveIntent.tags ?? []).some((tag) => !item.tags.includes(tag))))) {
            toast.warning("Already uploaded images cannot receive new upload tags");
        }
        if (queued.length > 0) addFiles(queued, effectiveIntent);
        if (unique.length === 0) {
            if (queued.length > 0) {
                toast.success("Updated queued images");
                if (!pathname.startsWith("/upload") && !intent.background) router.push("/upload");
            }
            return;
        }
        // The upload page opens at once. Files that turn out to be there already are
        // taken off the queue again.
        const early = !intent.background && !intent.stayOnPage;
        const from = window.location.pathname + window.location.search;
        const leaving = early && !pathname.startsWith("/upload");
        if (early) {
            addFiles(unique, effectiveIntent);
            if (leaving) router.push("/upload");
        }
        const queuedItem = (file: File) => useUploadStore.getState().items.find((item) => item.file === file);
        const takeOff = (files: File[]) => {
            if (early) useUploadStore.getState().removeItems(files.flatMap((file) => queuedItem(file)?.id ?? []));
        };
        let checked = () => {};
        if (early) trackUploadCheck(new Promise<void>((resolve) => { checked = resolve; }));

        const toastId = toast("Checking files...", {
            description: (
                <ProgressBarToast value={0} currentName={unique[0].name} />
            ),
            duration: Infinity,
        });

        const updateProgressBar = (completed: number) => {
            const percentage = Math.round((completed / unique.length) * 100);

            toast.message("Checking files...", {
                id: toastId,
                description: (
                    <ProgressBarToast
                        value={percentage}
                        currentName={unique[completed - 1].name}
                    />
                ),
            });
        };

        try {
            const { ready: newFiles, existing } = await checkForHashes(unique, updateProgressBar, user?.id);
            takeOff(unique.filter((file) => !newFiles.includes(file)));

            // Comparing images is slow, so several are only compared during the upload.
            const compareNow = newFiles.length === 1;
            const readyFiles: File[] = [];
            const notDuplicateOf = new Map<File, number[]>();
            let skipped = 0;
            for (const file of newFiles) {
                let duplicates: ImageDuplicate[] = [];
                if (compareNow) {
                    toast.message(t("upload.comparing"), { id: toastId });
                    try {
                        duplicates = await findDuplicates(file);
                    } catch (error) {
                        // The server checks again during the upload.
                        console.error(error);
                    }
                }
                if (duplicates[0]?.certain) {
                    existing.push(duplicates[0].image);
                    takeOff([file]);
                    continue;
                }
                if (duplicates.length > 0) {
                    if (!(await confirmDifferent(file, duplicates))) {
                        skipped++;
                        takeOff([file]);
                        continue;
                    }
                    const different = duplicates.map(({ image }) => image.id);
                    notDuplicateOf.set(file, different);
                    const item = queuedItem(file);
                    if (item) useUploadStore.getState().allowSimilar(item.id, different);
                }
                readyFiles.push(file);
            }

            for (const action of existing.length > 0 ? effectiveIntent.actions : []) {
                try {
                    await runUploadAction(action, existing.map(({ id }) => id));
                } catch (error) {
                    toast.error(`Could not add images to ${action.boardName}: ${error instanceof Error ? error.message : "Unknown error"}`);
                }
            }

            if (existing.length > 0) {
                toast.error(existing.length === 1 ? t("upload.alreadyExists") : t("upload.alreadyExistCount", { count: existing.length }));
                if (files.length === 1 && !intent.stayOnPage && !intent.background) {
                    // Going back should not end on an empty upload page.
                    if (leaving) router.replace(imagePath(existing[0]));
                    else router.push(imagePath(existing[0]));
                }
            }
            if (readyFiles.length === 0) {
                if (skipped > 0) toast.message(t("upload.duplicatesSkipped"), { id: toastId, description: null, duration: 3000 });
                else toast.dismiss(toastId);
                const isEmpty = useUploadStore.getState().items.length === 0;
                const opened = files.length === 1 && existing.length > 0;
                if (leaving && isEmpty && !opened && window.location.pathname.startsWith("/upload")) router.replace(from);
                return;
            }
            if (early) {
                toast.dismiss(toastId);
                return;
            }

            toast.success(`Added ${readyFiles.length} files`, {
                id: toastId,
                description: null,
                duration: intent.background ? 6000 : 3000,
                action: intent.background ? { label: t("upload.open"), onClick: () => router.push("/upload") } : undefined,
            });

            addFiles(readyFiles, effectiveIntent, notDuplicateOf);
            if (!pathname.startsWith("/upload") && !intent.background) {
                router.push("/upload");
            }
        } catch (error) {
            if (early) {
                // The files are queued, and the server checks again during the upload.
                console.error(error);
                toast.dismiss(toastId);
            } else toast.error(error instanceof Error ? error.message : "Could not check files", { id: toastId, duration: 4000 });
        } finally {
            checked();
        }
    };

    return handleDroppedFiles;
};

export default usePreUpload;
