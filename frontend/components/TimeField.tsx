"use client";

import { useEffect, useState } from "react";
import { useTranslations } from "@/contexts/LocaleContext";
import { refreshDelay, relativeTime } from "@/lib/relativeTime";

interface Props {
    time: string;
}

/** "5 min ago" for recent times, the date for older ones; hover for the full timestamp. */
const TimeField = ({ time }: Props) => {
    const { language, t } = useTranslations();
    const [now, setNow] = useState(() => Date.now());

    const date = new Date(time);
    const timestamp = date.getTime();
    const delay = refreshDelay(timestamp, now);

    useEffect(() => {
        if (delay === null) return;
        const interval = window.setInterval(() => setNow(Date.now()), delay);
        return () => window.clearInterval(interval);
    }, [delay]);

    // The API sends year 1 for times that were never set.
    if (Number.isNaN(timestamp) || date.getUTCFullYear() <= 1) return <span>—</span>;

    // Browsers lack Macedonian and Rusyn data; "uk" gives the same dd.mm.yyyy.
    const locale = language === "en" ? "en-GB" : "uk";
    const relative = relativeTime(timestamp, now);
    const text =
        relative.unit === "date"
            ? date.toLocaleDateString(locale)
            : "count" in relative
              ? t(`time.${relative.unit}`, { count: relative.count })
              : t(`time.${relative.unit}`);

    return (
        <time dateTime={date.toISOString()} title={date.toLocaleString(locale)}>
            {text}
        </time>
    );
};

export default TimeField;
