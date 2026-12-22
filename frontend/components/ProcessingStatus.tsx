"use client";

import { useEffect, useState } from "react";
import TimeField from "@/components/TimeField";
import { useTranslations } from "@/contexts/LocaleContext";
import { getImageProcessing } from "@/lib/api/generated/client";
import type { ImageProcessing } from "@/lib/api/generated/model";

const POLL_INTERVAL = 5_000;

const dotColors: Record<ImageProcessing["status"], string> = {
    pending: "bg-amber-400",
    running: "bg-sky-400 animate-pulse",
    ready: "bg-emerald-500",
    failed: "bg-destructive",
    cancelled: "bg-surface-50",
};

/** The image's background job in detail. The API only answers moderators. */
export default function ProcessingStatus({ imageId }: { imageId: number }) {
    const { language, t } = useTranslations();
    const [job, setJob] = useState<ImageProcessing | null>(null);
    const [unavailable, setUnavailable] = useState(false);
    const finished = job?.status === "ready" || job?.status === "cancelled";

    useEffect(() => {
        if (finished) return;

        let active = true;
        let inFlight = false;
        const refresh = async () => {
            if (inFlight) return;
            inFlight = true;
            try {
                const next = await getImageProcessing(imageId);
                if (!active) return;
                setJob(next);
                setUnavailable(false);
            } catch {
                // Keep polling: the API may only be restarting.
                if (active) setUnavailable(true);
            } finally {
                inFlight = false;
            }
        };
        void refresh();
        const interval = window.setInterval(() => void refresh(), POLL_INTERVAL);
        return () => {
            active = false;
            window.clearInterval(interval);
        };
    }, [imageId, finished]);

    // Until the first failure the date is only when the image was queued.
    const nextAttempt =
        job?.next_attempt_at && job.attempts > 0
            ? new Date(job.next_attempt_at)
            : null;

    return (
        <section className="flex flex-col gap-2">
            <h2 className="font-semibold text-sm">{t("processing.title")}</h2>
            <dl className="items-center gap-x-6 gap-y-2 grid grid-cols-[auto_1fr] text-sm [&_dd]:min-w-0 [&_dd]:text-right [&_dt]:text-muted-foreground">
                <dt>{t("processing.status")}</dt>
                <dd role="status" className="flex justify-end items-center gap-2">
                    {job && !unavailable && (
                        <span
                            aria-hidden="true"
                            className={`rounded-full size-2 ${dotColors[job.status]}`}
                        />
                    )}
                    {unavailable
                        ? t("processing.unavailable")
                        : job
                          ? t(`processing.${job.status}`)
                          : "…"}
                </dd>
                {job && (
                    <>
                        <dt>{t("processing.attempts")}</dt>
                        <dd className="tabular-nums">{job.attempts}</dd>
                    </>
                )}
                {nextAttempt && (
                    <>
                        <dt>{t("processing.nextAttempt")}</dt>
                        <dd className="tabular-nums">
                            {nextAttempt.toLocaleTimeString(
                                language === "en" ? "en-GB" : "uk",
                            )}
                        </dd>
                    </>
                )}
                {job?.updated_at && (
                    <>
                        <dt>{t("processing.updated")}</dt>
                        <dd><TimeField time={job.updated_at} /></dd>
                    </>
                )}
            </dl>
            {job?.last_error && (
                <p className="bg-surface-20 p-3 rounded-lg max-h-32 overflow-y-auto font-mono text-xs break-words">
                    {job.last_error}
                </p>
            )}
        </section>
    );
}
