"use client";
import { ImageMetadata } from "@/lib/api/generated/model/imageMetadata";
import { Pencil, Save, Trash2, X } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { toast } from "sonner";
import { useRouter } from "next/navigation";
import {
    deleteImage as deleteImageRequest,
    getImageByName,
    postTagsBatch,
    patchImage,
} from "@/lib/api/generated/client";
import { Button } from "@/components/ui/button";
import { useDialog } from "@/contexts/AlertDialogContext";
import TagSelector from "@/components/Tags/TagSelector";
import { imagePath } from "@/lib/image/imagePath";
import { sanitizeName } from "@/lib/sanitizeName";
import ApiError from "@/lib/api/error";
import { useTranslations } from "@/contexts/LocaleContext";

interface Props {
    image: ImageMetadata;
}

const EditImage = ({ image }: Props) => {
    const { t } = useTranslations();
    const router = useRouter();
    const confirm = useDialog();
    const [editing, setEditing] = useState(false);
    const [filename, setFilename] = useState(image.filename);
    const [tags, setTags] = useState(image.tags ?? []);
    const [newTags, setNewTags] = useState<string[]>([]);
    const [pending, setPending] = useState(false);

    useEffect(() => {
        if (editing) return;
        setFilename(image.filename);
        setTags(image.tags ?? []);
        setNewTags([]);
    }, [editing, image.filename, image.tags]);

    const save = useCallback(async () => {
        if (pending) return;
        setPending(true);
        try {
            // Older names can contain characters sanitizing removes, so an
            // untouched name is kept as it is.
            const nextFilename =
                filename === image.filename
                    ? filename
                    : sanitizeName(filename.trim());

            if (nextFilename && nextFilename !== image.filename) {
                try {
                    const existing = await getImageByName(nextFilename);
                    if (existing.id !== image.id) {
                        throw new Error(
                            t("image.nameExists", { name: nextFilename }),
                        );
                    }
                } catch (error) {
                    if (!(error instanceof ApiError && error.status === 404)) {
                        throw error;
                    }
                }
            }

            if (newTags.length > 0) {
                const result = await postTagsBatch(
                    { names: newTags },
                    { credentials: "include" },
                );
                if (result.failures?.length) {
                    throw new Error(
                        result.failures
                            .map(
                                (failure) =>
                                    `${failure.name}: ${failure.error}`,
                            )
                            .join(", "),
                    );
                }
            }

            const updated = await patchImage(
                image.id,
                { filename: nextFilename, tags: tags.concat(newTags) },
                { credentials: "include" },
            );
            setEditing(false);
            setNewTags([]);
            router.replace(imagePath(updated));
            router.refresh();
        } finally {
            setPending(false);
        }
    }, [filename, image.filename, image.id, newTags, pending, router, t, tags]);
    const fetchDelete = useCallback(async () => {
        if (pending) return;
        setPending(true);
        try {
            await deleteImageRequest(image.id, { credentials: "include" });
        } finally {
            setPending(false);
        }
    }, [image.id, pending]);

    const removeImage = useCallback(async () => {
        if (pending) return;
        const confirmed = await confirm(t("image.deleteConfirm", { name: image.filename || t("image.unnamed") }), {
            title: t("image.delete"),
            confirmText: t("common.delete"),
        });
        if (!confirmed) return;
        toast.promise(fetchDelete, {
            loading: t("common.loading"),
            success: () => {
                router.push("/");
                return t("image.deleted");
            },
            error: (error) => error.message,
        });
    }, [confirm, fetchDelete, image.filename, pending, router, t]);

    const cancel = () => {
        setFilename(image.filename);
        setTags(image.tags ?? []);
        setNewTags([]);
        setEditing(false);
    };

    if (!editing) {
        return (
            <div className="flex gap-2 pt-5 border-surface-20 border-t">
                <Button
                    variant="outline"
                    className="flex-1"
                    disabled={pending}
                    onClick={() => setEditing(true)}
                >
                    <Pencil /> {t("image.edit")}
                </Button>
                <Button
                    variant="outline"
                    className="flex-1 hover:border-destructive hover:text-destructive"
                    disabled={pending}
                    onClick={() => void removeImage()}
                >
                    <Trash2 /> {t("image.delete")}
                </Button>
            </div>
        );
    }

    return (
        <form
            className="flex flex-col gap-4 pt-5 border-surface-20 border-t"
            onSubmit={(event) => {
                event.preventDefault();
                void toast.promise(save(), {
                    loading: t("image.saving"),
                    success: t("image.updated"),
                    error: (error) => error.message,
                });
            }}
        >
            <label className="flex flex-col gap-1.5 text-sm">
                {t("image.name")}
                <input
                    autoFocus
                    className="px-3 py-2 text-base field-fill"
                    placeholder={t("image.unnamed")}
                    value={filename}
                    onChange={(event) =>
                        setFilename(sanitizeName(event.target.value))
                    }
                />
            </label>
            <div
                className="flex flex-col gap-1.5 text-sm"
                onKeyDown={(event) => {
                    // Enter picks a tag here; it must not submit the form.
                    if (event.key === "Enter") event.preventDefault();
                }}
            >
                {t("image.tags")}
                <TagSelector
                    inputStyle="flex flex-wrap gap-1 border rounded-md w-full h-full px-3 py-2"
                    tags={tags}
                    removeTag={(tag) =>
                        setTags((current) =>
                            current.filter((item) => item !== tag),
                        )
                    }
                    onTagsUpdate={setTags}
                    newTags={newTags}
                    removeNewTag={(tag) =>
                        setNewTags((current) =>
                            current.filter((item) => item !== tag),
                        )
                    }
                    onNewTagsUpdate={setNewTags}
                />
            </div>
            <div className="flex gap-2">
                <Button type="submit" className="flex-1" disabled={pending}>
                    <Save /> {t("common.save")}
                </Button>
                <Button
                    type="button"
                    variant="outline"
                    className="flex-1"
                    disabled={pending}
                    onClick={cancel}
                >
                    <X /> {t("common.cancel")}
                </Button>
            </div>
        </form>
    );
};

export default EditImage;
