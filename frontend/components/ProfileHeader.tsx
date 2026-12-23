"use client";

import { Pencil, Save, Shield, Trash2, X } from "lucide-react";
import { useRouter } from "next/navigation";
import { useState, useTransition } from "react";
import { toast } from "sonner";
import ImageSelector from "@/components/ImageSelector";
import ProfileImage from "@/components/ProfileImage";
import { Button } from "@/components/ui/button";
import { useDialog } from "@/contexts/AlertDialogContext";
import { useTranslations } from "@/contexts/LocaleContext";
import { deleteImagesByQuery, patchUser } from "@/lib/api/generated/client";
import { UserDataResponse } from "@/lib/api/generated/model";
import { sanitizeName } from "@/lib/sanitizeName";
import { isModerator } from "@/lib/user/user";

interface Props {
    user: UserDataResponse;
    canEdit: boolean;
}

/** The usual outline button hardly shows on the coloured header. */
const headerButton = "dark:bg-background/70";

/** Picture, name and actions of a user. Editing happens in place. */
export default function ProfileHeader({ user, canEdit }: Props) {
    const { t } = useTranslations();
    const router = useRouter();
    const confirm = useDialog();
    const [editing, setEditing] = useState(false);
    const [username, setUsername] = useState(user.username);
    const [pictureSource, setPictureSource] = useState<File | null>(null);
    const [requesting, setRequesting] = useState(false);
    const [refreshing, startRefresh] = useTransition();
    const pending = requesting || refreshing;
    // Google serves a small picture unless asked for a larger one.
    const picture = user.picture_url?.replace("s96-c", "s256-c");

    const request = async <T,>(action: () => Promise<T>): Promise<T> => {
        setRequesting(true);
        try {
            return await action();
        } finally {
            setRequesting(false);
        }
    };

    const startEditing = () => {
        setUsername(user.username);
        setEditing(true);
    };

    const save = () => {
        if (pending) return;
        const saving = request(async () => {
            // Older names can contain characters sanitizing removes, so an
            // untouched name is kept as it is.
            if (username === user.username) return setEditing(false);
            const nextUsername = sanitizeName(username.trim());
            if (!nextUsername) throw new Error(t("profile.usernameEmpty"));

            const updated = await patchUser(user.id, { username: nextUsername }, { credentials: "include" });
            startRefresh(() => {
                setEditing(false);
                router.replace(`/user/${encodeURIComponent(updated.username)}`);
                router.refresh();
            });
        });
        toast.promise(saving, {
            loading: t("image.saving"),
            success: t("profile.updated"),
            error: (error) => error.message,
        });
    };

    const uploadPicture = async (file: File, _mode: "fit" | "crop", sourceFile: File) => {
        const upload = request(async () => {
            const form = new FormData();
            form.append("picture", file);
            const response = await fetch(`/apilocal/user/${user.id}/picture`, {
                method: "POST",
                credentials: "include",
                body: form,
            });
            const result = await response.json().catch(() => null);
            if (!response.ok) throw new Error(result?.error ?? t("error.couldNotUploadProfilePicture"));
            setPictureSource(sourceFile);
            router.refresh();
        });
        toast.promise(upload, {
            loading: t("profile.pictureUploading"),
            success: t("profile.pictureUpdated"),
            error: (error) => error.message,
        });
        await upload;
    };

    const deleteImages = async () => {
        const confirmed = await confirm(t("profile.deleteImagesConfirm", { name: user.username }), {
            title: t("profile.deleteImages"),
            confirmText: t("common.delete"),
        });
        if (!confirmed) return;
        toast.promise(request(() => deleteImagesByQuery({ user_id: user.id }, { credentials: "include" })), {
            loading: t("common.loading"),
            success: () => {
                router.refresh();
                return t("profile.imagesDeleted");
            },
            error: (error) => error.message,
        });
    };

    return (
        <header className="relative p-5 sm:p-8 border-surface-20 border-b overflow-hidden">
            {/* The picture's own colours, blurred, fill the background. */}
            <div aria-hidden="true" className="absolute inset-0 opacity-25 blur-3xl scale-125 pointer-events-none">
                <ProfileImage src={picture} size={256} className="w-full h-full object-cover" />
            </div>

            <div className="relative flex sm:flex-row flex-col gap-5 sm:gap-6">
                <ProfileImage
                    src={picture}
                    size={256}
                    className="shadow-xl border-2 border-primary-0/60 rounded-lg size-28 sm:size-40 object-cover shrink-0"
                />

                <div className="flex flex-col flex-1 items-start gap-3 min-w-0">
                    {editing ? (
                        <>
                            <input
                                autoFocus
                                aria-label={t("profile.username")}
                                className="px-3 py-1.5 w-full max-w-md font-semibold text-2xl field-fill"
                                autoComplete="off"
                                spellCheck={false}
                                disabled={pending}
                                value={username}
                                onChange={(event) => setUsername(sanitizeName(event.target.value))}
                                onKeyDown={(event) => {
                                    if (event.key === "Enter") save();
                                    if (event.key === "Escape") setEditing(false);
                                }}
                            />
                            <div className="flex flex-wrap items-center gap-y-2">
                                <ImageSelector
                                    label={t("profile.changePicture")}
                                    editLabel={t("imageSelector.adjustSelected")}
                                    aspectRatio={1}
                                    currentFile={pictureSource}
                                    accept="image/png,image/jpeg,image/gif"
                                    outputType="image/jpeg"
                                    maxOutputDimension={1024}
                                    disabled={pending}
                                    onSelect={uploadPicture}
                                />
                            </div>
                        </>
                    ) : (
                        <h1 className="max-w-full font-semibold text-3xl break-words leading-tight">{user.username}</h1>
                    )}
                    {isModerator(user) && (
                        <span className="inline-flex items-center gap-1.5 bg-orange-400/15 px-2.5 py-1 rounded-md font-medium text-orange-400 text-sm">
                            <Shield size={14} /> {t("profile.moderator")}
                        </span>
                    )}
                </div>

                {canEdit && (
                    <div className="flex flex-wrap sm:flex-col gap-2 sm:w-44 shrink-0">
                        {editing ? (
                            <>
                                <Button disabled={pending} onClick={save}>
                                    <Save /> {t("common.save")}
                                </Button>
                                <Button variant="outline" className={headerButton} disabled={pending} onClick={() => setEditing(false)}>
                                    <X /> {t("common.cancel")}
                                </Button>
                                <Button
                                    variant="outline"
                                    className={`sm:mt-auto hover:border-destructive hover:text-destructive ${headerButton}`}
                                    disabled={pending}
                                    onClick={() => void deleteImages()}
                                >
                                    <Trash2 /> {t("profile.deleteImages")}
                                </Button>
                            </>
                        ) : (
                            <Button variant="outline" className={headerButton} disabled={pending} onClick={startEditing}>
                                <Pencil /> {t("profile.edit")}
                            </Button>
                        )}
                    </div>
                )}
            </div>
        </header>
    );
}
