"use client";
import { create } from "zustand";

interface Request {
    promise: Promise<string>;
    resolve: (token: string) => void;
    reject: (error: Error) => void;
}

interface CaptchaStore {
    request: Request | null;
    /** Returns the token of a captcha that BackgroundCaptcha solves. */
    ask: () => Promise<string>;
    /** Ends the request with a token or an error. */
    finish: (result: string | Error) => void;
}

const useCaptcha = create<CaptchaStore>((set, get) => ({
    request: null,
    ask: () => {
        const current = get().request;
        if (current) return current.promise;
        const { promise, resolve, reject } = Promise.withResolvers<string>();
        set({ request: { promise, resolve, reject } });
        return promise;
    },
    finish: (result) => {
        const { request } = get();
        set({ request: null });
        if (typeof result === "string") request?.resolve(result);
        else request?.reject(result);
    },
}));

export default useCaptcha;
