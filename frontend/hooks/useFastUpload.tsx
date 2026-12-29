"use client";

import { useRouter } from "next/navigation";
import { toast } from "sonner";
import ProgressBarToast from "@/components/ProgressBarToast";
import { useAuth } from "@/contexts/AuthContext";
import { useTranslations } from "@/contexts/LocaleContext";
import ApiError from "@/lib/api/error";
import { ImageDuplicate } from "@/lib/api/generated/model";
import { imageIdPath } from "@/lib/image/imagePath";
import { fileOrigin, saveOrigin } from "@/lib/image/fileOrigins";
import { runUploadAction } from "@/lib/image/runUploadAction";
import { createUploadSession, uploadImageBatch } from "@/lib/image/upload";
import { takeBatch } from "@/lib/image/uploadBatches";
import { notifyImagesUploaded } from "@/lib/image/uploadedImages";
import { UploadIntent } from "@/lib/image/uploadIntent";
import { checkForHashes, sanitizeFormats } from "@/lib/image/uploadPreprocessing";
import { forgetUploadSession, recallUploadSession } from "@/lib/image/uploadSession";
import useCaptcha from "./useCaptcha";
import useDuplicateDialog from "./useDuplicateDialog";
import { previewUploads } from "./useUploadPreviews";

interface Pending {
    id: string;
    file: File;
    notDuplicateOf?: number[];
}

/** Shared, because the token of a captcha only works once. */
let newSession: Promise<string> | null = null;

/**
 * Uploads files at once and without a name, instead of queueing them on the
 * upload page. The gallery with the given place shows them in the meantime.
 */
export default function useFastUpload() {
    const router = useRouter();
    const { user } = useAuth();
    const { t } = useTranslations();
    const askCaptcha = useCaptcha((state) => state.ask);
    const confirmDifferent = useDuplicateDialog();

    const messageOf = (error: unknown) => error instanceof Error ? error.message : t("upload.failed");

    const upload = async (files: File[], intent: UploadIntent = {}, place?: string) => {
        if (!user) return router.push("/login");
        const accepted = sanitizeFormats(files);
        if (accepted.length === 0) return;

        const toastId = toast.loading(t("upload.prepare"));
        const previews = place === undefined ? undefined : previewUploads(accepted, place);
        const uploaded: number[] = [];
        const existing: number[] = [];
        const similar: { item: Pending; duplicates: ImageDuplicate[] }[] = [];
        let failed: File[] = [];
        let lastError = "";
        let limited = false;
        const fail = (file: File, error: string) => {
            failed.push(file);
            previews?.discard(file);
            lastError = error;
        };

        const getSession = async () => recallUploadSession(user.id)
            ?? await (newSession ??= askCaptcha().then(createUploadSession).finally(() => { newSession = null; }));
        const send = async (batch: Pending[], onProgress: (loaded: number, total: number) => void) => {
            const attempt = async () => uploadImageBatch(
                { data: batch.map(({ id, notDuplicateOf }) => ({ client_id: id, name: "", tags: intent.tags ?? [], not_duplicate_of: notDuplicateOf })), common_tags: [] },
                batch.map(({ file }) => file),
                await getSession(),
                onProgress,
            );
            try {
                return await attempt();
            } catch (error) {
                if (!(error instanceof ApiError && (error.status === 401 || error.status === 403))) throw error;
                forgetUploadSession(); // The server no longer takes it.
                return attempt();
            }
        };

        const uploadAll = async (items: Pending[]) => {
            for (let start = 0; start < items.length;) {
                const batch = takeBatch(items, start);
                if (limited) {
                    batch.forEach(({ file }) => fail(file, t("upload.limitReached")));
                    start += batch.length;
                    continue;
                }
                const show = (part: number) => toast.loading(
                    part === 1 ? t("upload.processing", { count: batch.length }) : t("upload.uploading", { done: start, total: items.length }),
                    { id: toastId, description: <ProgressBarToast value={Math.round((start + batch.length * part) / items.length * 100)} currentName="" /> },
                );
                show(0);
                try {
                    const response = await send(batch, (loaded, total) => show(loaded / total));
                    for (const item of batch) {
                        const result = response.results?.find(({ client_id }) => client_id === item.id);
                        const duplicates = result?.duplicates ?? [];
                        if (result?.image) {
                            uploaded.push(result.image.id);
                            previews?.update(item.file, { imageId: result.image.id });
                            await saveOrigin(fileOrigin(item.file), result.image.id);
                        }
                        else if (duplicates[0]?.certain) {
                            existing.push(duplicates[0].image.id);
                            previews?.discard(item.file);
                        }
                        // Asked about later, so that the other images do not wait for an answer.
                        else if (duplicates.length > 0 && !item.notDuplicateOf) similar.push({ item, duplicates });
                        else if (result?.error?.includes("upload limit reached")) {
                            limited = true;
                            fail(item.file, t("upload.limitReached"));
                        } else fail(item.file, result?.error || t("upload.failed"));
                    }
                } catch (error) {
                    batch.forEach(({ file }) => fail(file, messageOf(error)));
                }
                start += batch.length;
                notifyImagesUploaded();
            }
        };

        try {
            // The first upload of a tab needs a captcha, which can be solved meanwhile.
            getSession().catch(() => {}); // Asked again if it fails.
            const checked = await checkForHashes(accepted, () => {}, user.id);
            for (const file of accepted) {
                if (checked.ready.includes(file)) previews?.update(file, { hash: checked.hashes.get(file) });
                else previews?.discard(file);
            }
            existing.push(...checked.existing.map(({ id }) => id));
            await uploadAll(checked.ready.map((file) => ({ id: crypto.randomUUID(), file })));

            const different: Pending[] = [];
            for (const { item, duplicates } of similar.splice(0)) {
                if (await confirmDifferent(item.file, duplicates)) different.push({ ...item, notDuplicateOf: duplicates.map(({ image }) => image.id) });
                else previews?.discard(item.file);
            }
            await uploadAll(different);

            for (const action of intent.actions ?? []) {
                try {
                    await runUploadAction(action, [...uploaded, ...existing]);
                } catch (error) {
                    toast.error(messageOf(error));
                }
            }
        } catch (error) {
            // Nothing was sent yet, because uploadAll keeps its errors.
            if (uploaded.length === 0 && failed.length === 0) failed = accepted;
            lastError = messageOf(error);
        }
        previews?.finish();

        const open = (ids: number[]) => ids.length === 1 ? { label: t("upload.openImage"), onClick: () => router.push(imageIdPath(ids[0])) } : undefined;
        if (uploaded.length > 0) toast.success(t("upload.fastDone", { count: uploaded.length }), { id: toastId, description: null, duration: 5000, action: open(uploaded) });
        else toast.dismiss(toastId);
        if (existing.length > 0) toast.message(existing.length === 1 ? t("upload.alreadyExists") : t("upload.alreadyExistCount", { count: existing.length }), { action: open(existing) });
        if (failed.length > 0) toast.error(t("upload.fastFailed", { count: failed.length, error: lastError }), {
            duration: 15000,
            action: { label: t("common.retry"), onClick: () => void upload(failed, intent, place) },
        });
    };

    return upload;
}
