"use client";

import { ReactNode, useEffect, useState } from "react";
import Link from "next/link";
import { ImageIcon } from "lucide-react";
import PreviewDialog from "@/components/PreviewDialog";
import TimeField from "@/components/TimeField";
import VisibilityBadge from "@/components/VisibilityBadge";
import { primaryButton, secondaryButton } from "@/components/controls";
import { useTranslations } from "@/contexts/LocaleContext";
import { getImage, getUser } from "@/lib/api/generated/client";
import { ImageMetadata, UserDataResponse } from "@/lib/api/generated/model";
import { imagePath, tagPath } from "@/lib/image/imagePath";

interface Props {
    image: ImageMetadata;
    /** What the gallery is for, if that is more than looking. */
    action?: ReactNode;
    onClose: () => void;
}

/** Shows an uploaded image large, with its name and tags. */
export default function ImagePreview({ image: listed, action, onClose }: Props) {
    const { t } = useTranslations();
    // It may have got other tags since the gallery was loaded.
    const [image, setImage] = useState(listed);
    const [uploader, setUploader] = useState<UserDataResponse | null>(null);
    // The server leaves them out if there are none.
    const tags = image.tags ?? [];
    const name = image.filename || t("image.unnamed");

    useEffect(() => {
        let open = true;
        getImage(listed.id).then((loaded) => { if (open) setImage(loaded); }, () => {});
        getUser(listed.user_id).then((loaded) => { if (open) setUploader(loaded); }, () => {});
        return () => { open = false; };
    }, [listed]);

    return (
        <PreviewDialog
            label={name}
            src={`/apilocal/image/hash/${encodeURIComponent(image.hash)}/raw`}
            alt={name}
            width={image.width}
            height={image.height}
            onClose={onClose}
            text={(image.filename || tags.length > 0) && (
                <div className="flex flex-wrap items-center gap-2 max-h-32 overflow-y-auto text-sm">
                    {image.filename && <span className="mr-2 font-medium break-all">{image.filename}</span>}
                    {tags.map((tag) => <Link key={tag} href={tagPath(tag)} className="bg-surface-20 hover:bg-surface-30 px-3 py-1 rounded-full max-w-full truncate transition-colors">{tag}</Link>)}
                </div>
            )}
            details={<>
                {uploader && <Link href={`/user/${uploader.username}`} className="font-medium hover:underline truncate">{uploader.username}</Link>}
                <TimeField time={image.uploaded_at} />
                {image.visibility !== "public" && <VisibilityBadge visibility={image.visibility} />}
            </>}
            actions={<>
                <Link href={imagePath(image)} className={action ? secondaryButton : primaryButton}><ImageIcon size={16} />{t("gallery.openPage")}</Link>
                {action}
            </>}
        />
    );
}
