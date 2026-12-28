import Image from "next/image";
import React from "react";
import Link from "next/link";
import UserPicture from "@/components/Navbar/UserPicture";
import TimeField from "./TimeField";
import { isModerator } from "@/lib/user/user";
import {
    EditableName,
    EditableTags,
    EditableVisibility,
    EditImageButtons,
    ImageEditorProvider,
} from "./EditImage";
import { getUser, listImageOrigins } from "@/lib/api/generated/server";
import { getLoggedUser } from "@/lib/user/user.server";
import { ImageMetadata, UserDataResponse } from "@/lib/api/generated/model";
import AddToBoard from "@/components/Boards/AddToBoard";
import ImageMetadataLabels from "@/components/ImageMetadataLabels";
import EmbeddingStatus from "@/components/EmbeddingStatus";
import ProcessingStatus from "@/components/ProcessingStatus";
import ImageActions from "@/components/ImageActions";
import CopyHash from "@/components/CopyHash";
import ImageOrigins from "@/components/ImageOrigins";
import VisibilityBadge from "@/components/VisibilityBadge";
import { skipsOptimizer } from "@/lib/visibility";
import { tagPath } from "@/lib/image/imagePath";

interface Props {
    image: ImageMetadata;
}

const SectionTitle = ({ children }: { children: React.ReactNode }) => (
    <h2 className="font-semibold text-sm">{children}</h2>
);

const Uploader = ({ user, time }: { user: UserDataResponse; time: string }) => (
    <div className="flex items-center gap-3 min-w-0">
        <Link href={`/user/${user.username}`} aria-hidden="true" tabIndex={-1}>
            <UserPicture user={user} />
        </Link>
        <div className="min-w-0 leading-snug">
            <Link
                href={`/user/${user.username}`}
                className={`block truncate font-medium hover:underline ${isModerator(user) ? "text-orange-400" : ""}`}
            >
                {user.username}
            </Link>
            <div className="text-muted-foreground text-sm">
                <TimeField time={time} />
            </div>
        </div>
    </div>
);

const ImageContent: React.FC<Props> = async ({ image }) => {
    const [user, imageOwner, origins] = await Promise.all([
        getLoggedUser(),
        getUser(image.user_id).catch(() => null),
        listImageOrigins(image.id).catch(() => []),
    ]);
    const moderator = !!user && isModerator(user);
    const canEdit = moderator || user?.id === image.user_id;
    // Everything else about an unlisted image is only for its owner.
    const reachable = image.visibility !== "unlisted" || user?.id === image.user_id;
    const tags = image.tags ?? [];

    // By hash, so the picture keeps working while the image is being renamed.
    const source = `/apilocal/image/hash/${image.hash}`;

    return (
        <div className="flex lg:flex-row flex-col w-full h-full overflow-y-auto lg:overflow-hidden">
            <div className="relative flex lg:flex-1 [container-type:inline-size] lg:[container-type:size] justify-center items-center p-4 lg:p-6 min-w-0 lg:min-h-0 overflow-hidden shrink-0 lg:shrink">
                {/* The picture's own colours, blurred, fill the space around it. */}
                <Image
                    src={`${source}/thumb`}
                    alt=""
                    aria-hidden="true"
                    fill
                    unoptimized={skipsOptimizer(image)}
                    sizes="320px"
                    className="opacity-25 blur-3xl scale-125 object-cover pointer-events-none"
                />
                {/* As large as the space allows, also when the file itself is smaller. */}
                <Image
                    src={`${source}/raw`}
                    alt={image.filename}
                    width={image.width}
                    height={image.height}
                    priority
                    unoptimized={skipsOptimizer(image)}
                    style={{ "--ratio": image.width / image.height } as React.CSSProperties}
                    className="relative shadow-2xl rounded-lg w-[min(100cqw,70svh*var(--ratio))] lg:w-[min(100cqw,100cqh*var(--ratio))] h-auto"
                />
            </div>

            <ImageEditorProvider key={image.id} image={image}>
                <aside className="flex flex-col gap-6 p-5 border-surface-20 border-t lg:border-t-0 lg:border-l w-full lg:w-96 lg:overflow-y-auto shrink-0 glass scrollbar-thin">
                    <header className="flex flex-col gap-4">
                        <EditableName>
                            <h1 className={`font-semibold text-xl break-words leading-tight ${image.filename ? "" : "text-muted-foreground"}`}>
                                {image.filename || <ImageMetadataLabels kind="unnamed" />}
                            </h1>
                        </EditableName>
                        {imageOwner && (
                            <Uploader user={imageOwner} time={image.uploaded_at} />
                        )}
                        <EditableVisibility><VisibilityBadge visibility={image.visibility} /></EditableVisibility>
                        <ImageActions
                            image={image}
                            canSearch={reachable}
                            source={`${source}/raw`}
                            filename={image.filename || `image_${image.id}`}
                            format={image.format}
                            tags={tags}
                            canUpload={!!user}
                            canReplace={canEdit}
                        />
                    </header>

                    <section className="flex flex-col gap-2">
                        <SectionTitle>
                            <ImageMetadataLabels kind="tags" />
                        </SectionTitle>
                        <EditableTags>
                            {tags.length > 0 ? (
                                <ul className="flex flex-wrap gap-2">
                                    {tags.map((tag) => (
                                        <li key={tag} className="max-w-full">
                                            <Link
                                                href={tagPath(tag)}
                                                className="block bg-surface-20 hover:bg-surface-30 px-3 py-1 rounded-full text-sm truncate transition-colors"
                                            >
                                                {tag}
                                            </Link>
                                        </li>
                                    ))}
                                </ul>
                            ) : (
                                <p className="text-muted-foreground text-sm">
                                    <ImageMetadataLabels kind="noTags" />
                                </p>
                            )}
                        </EditableTags>
                    </section>

                    <ImageOrigins origins={origins} />

                    <section className="flex flex-col gap-2">
                        <SectionTitle>
                            <ImageMetadataLabels kind="details" />
                        </SectionTitle>
                        <dl className="items-center gap-x-6 gap-y-2 grid grid-cols-[auto_1fr] text-sm [&_dd]:min-w-0 [&_dd]:text-right [&_dt]:text-muted-foreground">
                            <dt><ImageMetadataLabels kind="resolution" /></dt>
                            <dd className="tabular-nums">{image.width} × {image.height}</dd>
                            <dt><ImageMetadataLabels kind="format" /></dt>
                            <dd className="uppercase">{image.format}</dd>
                            <dt>SHA-256</dt>
                            <dd><CopyHash hash={image.hash} /></dd>
                        </dl>
                        {!moderator && reachable && (
                            <EmbeddingStatus
                                key={image.hash}
                                imageId={image.id}
                                initialStatus={image.embedding_status}
                            />
                        )}
                    </section>

                    {moderator && reachable && <ProcessingStatus key={image.hash} imageId={image.id} />}

                    {user && reachable && <AddToBoard imageId={image.id} />}
                    {canEdit && <EditImageButtons />}
                </aside>
            </ImageEditorProvider>
        </div>
    );
};

export default ImageContent;
