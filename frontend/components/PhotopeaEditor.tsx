"use client";

import { Loader2, Replace, Save, X } from "lucide-react";
import { useRouter } from "next/navigation";
import { Dialog } from "radix-ui";
import { useCallback, useEffect, useRef, useState } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { useDialog } from "@/contexts/AlertDialogContext";
import { useTranslations } from "@/contexts/LocaleContext";
import usePreUpload from "@/hooks/usePreUpload";
import useUploadStore from "@/hooks/useUploadStore";
import { putImageFile } from "@/lib/api/generated/client";
import { sanitizeName } from "@/lib/sanitizeName";

const photopeaOrigin = "https://www.photopea.com";
const saveScript = 'app.activeDocument.saveToOE("png");';
// File > Save inside Photopea saves a new image, which never loses anything.
const photopeaUrl = `${photopeaOrigin}#${encodeURIComponent(
    JSON.stringify({ environment: { customIO: { save: saveScript } } }),
)}`;

// Photopea says "done" once it has started and again after every message.
type Phase = "starting" | "opening" | "ready" | "saving" | "storing";
type Target = "new" | "original";

interface Props {
    imageId: number;
    source: string;
    filename: string;
    tags: string[];
    canReplace: boolean;
    onClose: () => void;
}

/**
 * Edits the image in Photopea. The result goes to the upload queue as a new
 * image, or replaces the file of the original.
 */
export default function PhotopeaEditor({ imageId, source, filename, tags, canReplace, onClose }: Props) {
    const { t } = useTranslations();
    const router = useRouter();
    const confirm = useDialog();
    const queueUpload = usePreUpload();
    const frame = useRef<HTMLIFrameElement>(null);
    const phaseRef = useRef<Phase>("starting");
    const targetRef = useRef<Target>("new");
    const [phase, setPhaseState] = useState<Phase>("starting");

    const setPhase = useCallback((next: Phase) => {
        phaseRef.current = next;
        setPhaseState(next);
    }, []);

    const openImage = async () => {
        setPhase("opening");
        try {
            const response = await fetch(source);
            if (!response.ok) throw new Error(`Image request failed with ${response.status}`);
            const data = await response.arrayBuffer();
            frame.current?.contentWindow?.postMessage(data, photopeaOrigin, [data]);
        } catch (error) {
            console.error(error);
            toast.error(t("image.editorOpenFailed"));
            onClose();
        }
    };

    const storeEdited = async (data: ArrayBuffer) => {
        const target = targetRef.current;
        targetRef.current = "new";
        setPhase("storing");
        const file = new File([data], `${sanitizeName(`${filename}_edited`)}.png`, {
            type: "image/png",
        });
        if (target === "original") {
            try {
                await putImageFile(imageId, { file }, { credentials: "include" });
                toast.success(t("image.replaced"));
                onClose();
                router.refresh();
            } catch (error) {
                toast.error(error instanceof Error ? error.message : t("image.editorSaveFailed"));
                setPhase("ready");
            }
            return;
        }
        await queueUpload([file], { tags, stayOnPage: true });
        // Keep the editor open when the edit was not queued, so it is not lost.
        if (useUploadStore.getState().hasFile(file)) onClose();
        else setPhase("ready");
    };

    const handleMessage = (event: MessageEvent) => {
        if (event.origin !== photopeaOrigin || event.source !== frame.current?.contentWindow) return;
        const current = phaseRef.current;

        if (event.data instanceof ArrayBuffer) {
            if (current === "ready" || current === "saving") void storeEdited(event.data);
            return;
        }
        if (event.data !== "done") return;
        if (current === "starting") void openImage();
        else if (current === "opening") setPhase("ready");
        else if (current === "saving") {
            // The script finished without sending a file, e.g. the document was closed.
            targetRef.current = "new";
            setPhase("ready");
            toast.error(t("image.editorSaveFailed"));
        }
    };

    const messageHandler = useRef(handleMessage);
    useEffect(() => {
        messageHandler.current = handleMessage;
    });
    useEffect(() => {
        const listener = (event: MessageEvent) => messageHandler.current(event);
        window.addEventListener("message", listener);
        return () => window.removeEventListener("message", listener);
    }, []);

    const save = (target: Target) => {
        targetRef.current = target;
        setPhase("saving");
        frame.current?.contentWindow?.postMessage(saveScript, photopeaOrigin);
    };

    const replace = async () => {
        if (await confirm(t("image.replaceConfirm"), { title: t("image.replaceOriginal"), confirmText: t("image.replace") }))
            save("original");
    };

    const close = async () => {
        const hasDocument = phase !== "starting" && phase !== "opening";
        if (hasDocument && !(await confirm(t("image.editorDiscard"), { confirmText: t("image.editorDiscardConfirm") })))
            return;
        onClose();
    };

    const busy = phase !== "ready";

    return (
        <Dialog.Root open onOpenChange={() => void close()}>
            <Dialog.Portal>
                <Dialog.Content
                    aria-describedby={undefined}
                    className="z-50 fixed inset-0 flex flex-col bg-background outline-none"
                >
                    <div className="flex items-center gap-2 p-2 border-surface-20 border-b">
                        <Dialog.Title className="flex-1 px-2 min-w-0 font-medium text-sm truncate">
                            {filename}
                        </Dialog.Title>
                        <Button size="sm" disabled={busy} onClick={() => save("new")}>
                            {busy ? <Loader2 className="animate-spin" /> : <Save />}
                            {busy ? t("common.loading") : t("image.saveAsNew")}
                        </Button>
                        {canReplace && (
                            <Button size="sm" variant="outline" disabled={busy} onClick={() => void replace()}>
                                <Replace /> {t("image.replaceOriginal")}
                            </Button>
                        )}
                        <Button
                            size="sm"
                            variant="outline"
                            disabled={phase === "storing"}
                            onClick={() => void close()}
                        >
                            <X /> {t("common.cancel")}
                        </Button>
                    </div>
                    <iframe
                        ref={frame}
                        src={photopeaUrl}
                        title="Photopea"
                        className="flex-1 border-0 w-full min-h-0"
                    />
                </Dialog.Content>
            </Dialog.Portal>
        </Dialog.Root>
    );
}
