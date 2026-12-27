"use client";

/** Not at the last moment, because an upload takes a while. */
const MARGIN_MS = 10 * 60 * 1000;
const KEY = "upload-session";

/** Keeps the token of a captcha for this tab. It has the user and the end: `user.seconds.signature`. */
export function rememberUploadSession(token: string) {
    try {
        sessionStorage.setItem(KEY, token);
    } catch {
        // The captcha is only asked again.
    }
}

export function forgetUploadSession() {
    try {
        sessionStorage.removeItem(KEY);
    } catch {
        // Nothing was kept either.
    }
}

/** The kept token, if it still works for this user. */
export function recallUploadSession(userId: number, now = Date.now()): string | null {
    try {
        const token = sessionStorage.getItem(KEY);
        const [owner, expires] = token?.split(".") ?? [];
        return owner === String(userId) && Number(expires) * 1000 - MARGIN_MS > now ? token : null;
    } catch {
        return null;
    }
}
