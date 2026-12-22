const SECOND = 1000;
const MINUTE = 60 * SECOND;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

/** From this age on, the date is shown instead of "… ago". */
export const DATE_THRESHOLD = 7 * DAY;

export type RelativeTime =
    | { unit: "now" | "day" | "date" }
    | { unit: "seconds" | "minutes" | "hours" | "days"; count: number };

export function relativeTime(time: number, now: number): RelativeTime {
    // A slightly fast server clock must not produce negative ages.
    const age = Math.max(0, now - time);
    if (age < 5 * SECOND) return { unit: "now" };
    if (age < MINUTE) return { unit: "seconds", count: Math.floor(age / SECOND) };
    if (age < HOUR) return { unit: "minutes", count: Math.floor(age / MINUTE) };
    if (age < DAY) return { unit: "hours", count: Math.floor(age / HOUR) };
    if (age < 2 * DAY) return { unit: "day" };
    if (age < DATE_THRESHOLD) return { unit: "days", count: Math.floor(age / DAY) };
    return { unit: "date" };
}

/** How long the text for this age can stay on screen before it needs a refresh. */
export function refreshDelay(time: number, now: number): number | null {
    const age = now - time;
    if (age < MINUTE) return SECOND;
    if (age < DATE_THRESHOLD) return MINUTE;
    return null;
}
