"use client";
import { ImageMetadata } from "@/lib/api/generated/model/imageMetadata";
import { Pencil, Save, Trash2, X } from "lucide-react";
import {
    createContext,
    ReactNode,
    useContext,
    useState,
    useTransition,
} from "react";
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
import VisibilitySelect from "@/components/VisibilitySelect";
import { AccessVisibility } from "@/lib/api/generated/model/accessVisibility";
import TagSelector from "@/components/Tags/TagSelector";
import { imagePath } from "@/lib/image/imagePath";
import { sanitizeName } from "@/lib/sanitizeName";
import ApiError from "@/lib/api/error";
import { useTranslations } from "@/contexts/LocaleContext";

interface ImageEditor {
    editing: boolean;
    pending: boolean;
    filename: string;
    visibility: AccessVisibility;
    setVisibility: (visibility: AccessVisibility) => void;
    tags: string[];
    newTags: string[];
    setFilename: (filename: string) => void;
    setTags: React.Dispatch<React.SetStateAction<string[]>>;
    setNewTags: React.Dispatch<React.SetStateAction<string[]>>;
    start: () => void;
    cancel: () => void;
    save: () => void;
    remove: () => void;
}

const ImageEditorContext = createContext<ImageEditor | null>(null);

const useImageEditor = () => {
    const editor = useContext(ImageEditorContext);
    if (!editor) throw new Error("ImageEditorProvider is missing");
    return editor;
};

/** Shares one edit mode between the name, the tags and the buttons. */
export const ImageEditorProvider = ({
    image,
    children,
}: {
    image: ImageMetadata;
    children: ReactNode;
}) => {
    const { t } = useTranslations();
    const router = useRouter();
    const confirm = useDialog();
    const [editing, setEditing] = useState(false);
    const [filename, setFilename] = useState(image.filename);
    const [visibility, setVisibility] = useState(image.visibility);
    const [tags, setTags] = useState(image.tags ?? []);
    const [newTags, setNewTags] = useState<string[]>([]);
    const [requesting, setRequesting] = useState(false);
    const [refreshing, startRefresh] = useTransition();
    const pending = requesting || refreshing;

    const start = () => {
        setFilename(image.filename);
        setVisibility(image.visibility);
        setTags(image.tags ?? []);
        setNewTags([]);
        setEditing(true);
    };

    const saveChanges = async () => {
        setRequesting(true);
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
                    if (existing.id !== image.id && existing.user_id === image.user_id) {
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
                { filename: nextFilename, tags: tags.concat(newTags), visibility },
                { credentials: "include" },
            );
            // The inputs stay until the new data is there, so the old name
            // and tags do not flash.
            startRefresh(() => {
                setEditing(false);
                router.replace(imagePath(updated));
                router.refresh();
            });
        } finally {
            setRequesting(false);
        }
    };

    const save = () => {
        if (pending) return;
        toast.promise(saveChanges(), {
            loading: t("image.saving"),
            success: t("image.updated"),
            error: (error) => error.message,
        });
    };

    const deleteImage = async () => {
        setRequesting(true);
        try {
            await deleteImageRequest(image.id, { credentials: "include" });
        } finally {
            setRequesting(false);
        }
    };

    const remove = async () => {
        if (pending) return;
        const confirmed = await confirm(
            t("image.deleteConfirm", {
                name: image.filename || t("image.unnamed"),
            }),
            {
                title: t("image.delete"),
                confirmText: t("common.delete"),
            },
        );
        if (!confirmed) return;
        toast.promise(deleteImage, {
            loading: t("common.loading"),
            success: () => {
                router.push("/");
                return t("image.deleted");
            },
            error: (error) => error.message,
        });
    };

    return (
        <ImageEditorContext
            value={{
                editing,
                pending,
                filename,
                visibility,
                setVisibility,
                tags,
                newTags,
                setFilename,
                setTags,
                setNewTags,
                start,
                cancel: () => setEditing(false),
                save,
                remove: () => void remove(),
            }}
        >
            {children}
        </ImageEditorContext>
    );
};

/** Shows the name (children), or its input while editing. */
export const EditableName = ({ children }: { children: ReactNode }) => {
    const { t } = useTranslations();
    const { editing, pending, filename, setFilename, save, cancel } =
        useImageEditor();
    if (!editing) return children;

    return (
        <input
            autoFocus
            aria-label={t("image.name")}
            className="px-3 py-2 w-full font-semibold text-xl leading-tight field-fill"
            placeholder={t("image.unnamed")}
            autoComplete="off"
            spellCheck={false}
            disabled={pending}
            value={filename}
            onChange={(event) => setFilename(sanitizeName(event.target.value))}
            onKeyDown={(event) => {
                if (event.key === "Enter") save();
                if (event.key === "Escape") cancel();
            }}
        />
    );
};

/** Shows who can see the image (children), or the choice while editing. */
export const EditableVisibility = ({ children }: { children: ReactNode }) => {
    const { editing, pending, visibility, setVisibility } = useImageEditor();
    return editing ? <VisibilitySelect value={visibility} onChange={setVisibility} disabled={pending} /> : children;
};

/** Shows the tags (children), or their input while editing. */
export const EditableTags = ({ children }: { children: ReactNode }) => {
    const { editing, tags, newTags, setTags, setNewTags } = useImageEditor();
    if (!editing) return children;

    return (
        <TagSelector
            inputStyle="flex flex-wrap gap-1 border rounded-md w-full h-full px-3 py-2"
            tags={tags}
            removeTag={(tag) =>
                setTags((current) => current.filter((item) => item !== tag))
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
    );
};

export const EditImageButtons = () => {
    const { t } = useTranslations();
    const { editing, pending, start, remove, save, cancel } = useImageEditor();

    if (editing) {
        // Sticky, so saving is in reach of the fields. Not right below the
        // tags, where the tag suggestions would cover the buttons.
        return (
            <div className="bottom-0 lg:-bottom-5 z-10 sticky flex gap-2 bg-background -mx-5 -mb-5 p-5 border-surface-20 border-t">
                <Button className="flex-1" disabled={pending} onClick={save}>
                    <Save /> {t("common.save")}
                </Button>
                <Button
                    variant="outline"
                    className="flex-1"
                    disabled={pending}
                    onClick={cancel}
                >
                    <X /> {t("common.cancel")}
                </Button>
            </div>
        );
    }

    return (
        <div className="flex gap-2 pt-5 border-surface-20 border-t">
            <Button
                variant="outline"
                className="flex-1"
                disabled={pending}
                onClick={start}
            >
                <Pencil /> {t("image.edit")}
            </Button>
            <Button
                variant="outline"
                className="flex-1 hover:border-destructive hover:text-destructive"
                disabled={pending}
                onClick={remove}
            >
                <Trash2 /> {t("image.delete")}
            </Button>
        </div>
    );
};
