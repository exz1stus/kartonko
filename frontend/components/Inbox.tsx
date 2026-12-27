"use client";

import { useCallback, useEffect, useState } from "react";
import { ExternalLink } from "lucide-react";
import { toast } from "sonner";
import { INBOX_EVENT } from "@/components/InboxLink";
import Scrollbar from "@/components/template/Scrollbar";
import { Button } from "@/components/ui/button";
import { useAuth } from "@/contexts/AuthContext";
import { useTranslations } from "@/contexts/LocaleContext";
import ApiError from "@/lib/api/error";
import { decideDiscoverReview, getGetRawDiscoverReviewUrl, listDiscoverReviews } from "@/lib/api/generated/client";
import { DiscoverDecisionDecision, DiscoverReview } from "@/lib/api/generated/model";
import { imagePath } from "@/lib/image/imagePath";

const PAGE = 20;
/** Loads more when this many are left. */
const FEW = 5;

const frame = "flex justify-center items-center bg-black/20 border border-surface-20 rounded-lg h-[34vh] overflow-hidden";
const picture = "max-w-full max-h-full object-contain";

/** Synced images that look like others, for the user to decide about. */
export default function Inbox() {
    const { t } = useTranslations();
    const { user } = useAuth();
    const [reviews, setReviews] = useState<DiscoverReview[] | null>(null);
    const [more, setMore] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [deciding, setDeciding] = useState<number | null>(null);

    // Always from the start, because decided ones leave the list.
    const load = useCallback(async () => {
        try {
            const loaded = await listDiscoverReviews({ limit: PAGE });
            setReviews(loaded);
            setMore(loaded.length === PAGE);
            setError(null);
        } catch (cause) {
            setError(cause instanceof Error ? cause.message : String(cause));
        }
    }, []);
    // eslint-disable-next-line react-hooks/set-state-in-effect -- Only after the request.
    useEffect(() => { void load(); }, [load]);

    const decide = async (review: DiscoverReview, decision: DiscoverDecisionDecision) => {
        if (deciding !== null) return;
        setDeciding(review.id);
        try {
            await decideDiscoverReview(review.id, { decision });
        } catch (cause) {
            // Somebody may have decided in another tab.
            if (!(cause instanceof ApiError && cause.status === 404)) {
                toast.error(cause instanceof Error ? cause.message : String(cause));
                setDeciding(null);
                return;
            }
            toast.message(t("inbox.gone"));
        }
        const left = (reviews ?? []).filter(({ id }) => id !== review.id);
        setReviews(left);
        window.dispatchEvent(new Event(INBOX_EVENT));
        if (more && left.length < FEW) await load();
        setDeciding(null);
    };

    return (
        <Scrollbar className="overflow-x-hidden">
            <div className="space-y-6 mx-auto px-4 sm:px-8 py-6 max-w-4xl">
                <header>
                    <h1 className="font-semibold text-3xl">{t("nav.inbox")}</h1>
                    <p className="mt-1 text-muted-foreground text-sm">{t("inbox.about")}</p>
                </header>
                {error && <p role="alert" className="text-red-500">{error} <button onClick={() => void load()} className="underline">{t("common.retry")}</button></p>}
                {!error && reviews === null && <p role="status" className="text-muted-foreground">{t("common.loading")}</p>}
                {reviews?.length === 0 && <p className="p-8 border border-surface-20 rounded-2xl text-center">{t("inbox.empty")}</p>}
                {reviews?.map((review) => {
                    const [best, ...others] = review.similar;
                    const canReplace = !!user && review.similar.some(({ image }) => image.user_id === user.id || user.privilege === "Moderator");
                    const source = `/api${getGetRawDiscoverReviewUrl(review.id)}`;
                    return (
                        <article key={review.id} className="space-y-3 p-4 border border-surface-20 rounded-2xl content-card">
                            <div className="gap-3 grid grid-cols-2 text-sm">
                                <figure className="space-y-1 min-w-0">
                                    <a href={source} target="_blank" rel="noreferrer" className={frame}>
                                        {/* eslint-disable-next-line @next/next/no-img-element */}
                                        <img src={source} alt={t("inbox.new")} className={picture} />
                                    </a>
                                    <figcaption>{t("inbox.new")} <span className="text-muted-foreground tabular-nums">{review.width} × {review.height} <span className="uppercase">{review.format}</span></span></figcaption>
                                </figure>
                                <figure className="space-y-1 min-w-0">
                                    {best ? <>
                                        <a href={imagePath(best.image)} target="_blank" rel="noreferrer" className={frame}>
                                            {/* eslint-disable-next-line @next/next/no-img-element */}
                                            <img src={`/apilocal/image/hash/${best.image.hash}/raw`} alt={best.image.filename || t("image.unnamed")} className={picture} />
                                        </a>
                                        <figcaption>{t("upload.existingImage", { percent: Math.round(best.score * 100) })} <span className="text-muted-foreground tabular-nums">{best.image.width} × {best.image.height} <span className="uppercase">{best.image.format}</span></span></figcaption>
                                    </> : <div className={`p-4 text-center text-muted-foreground ${frame}`}>{t("inbox.deleted")}</div>}
                                </figure>
                            </div>
                            <p className="flex flex-wrap items-center gap-x-3 text-muted-foreground text-sm">
                                <span className="truncate">{review.origin.title}</span>
                                {review.origin.url && <a href={review.origin.url} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 underline">{t("discover.openPost")} <ExternalLink size={13} /></a>}
                                {others.length > 0 && <span>{t("inbox.others", { count: others.length })}</span>}
                            </p>
                            <div className="flex flex-wrap gap-2">
                                <Button disabled={deciding !== null} onClick={() => void decide(review, "keep")}>{best ? t("inbox.keep") : t("inbox.add")}</Button>
                                {canReplace && <Button variant="outline" disabled={deciding !== null} title={t("inbox.replaceHelp")} onClick={() => void decide(review, "replace")}>{t("inbox.replace")}</Button>}
                                <Button variant="outline" disabled={deciding !== null} title={t("inbox.skipHelp")} onClick={() => void decide(review, "skip")}>{t("inbox.skip")}</Button>
                            </div>
                        </article>
                    );
                })}
            </div>
        </Scrollbar>
    );
}
