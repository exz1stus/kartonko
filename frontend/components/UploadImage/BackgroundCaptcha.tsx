"use client";

import { useState } from "react";
import { Turnstile } from "@marsidev/react-turnstile";
import { X } from "lucide-react";
import { useTranslations } from "@/contexts/LocaleContext";
import useCaptcha from "@/hooks/useCaptcha";

/** Solves a captcha outside of the upload page. It only shows up if the user has to do something. */
export default function BackgroundCaptcha() {
    const requested = useCaptcha((state) => state.request !== null);
    return requested ? <Captcha /> : null;
}

function Captcha() {
    const { t } = useTranslations();
    const finish = useCaptcha((state) => state.finish);
    const [interactive, setInteractive] = useState(false);
    const fail = () => finish(new Error(t("upload.captchaFailed")));
    return (
        <div
            role={interactive ? "dialog" : undefined}
            aria-label={interactive ? t("upload.captcha") : undefined}
            className={interactive ? "right-4 bottom-4 z-50 fixed flex flex-col gap-3 bg-surface-0 shadow-xl p-4 border border-surface-30 rounded-2xl" : "right-0 bottom-0 fixed"}
        >
            {interactive && (
                <div className="flex justify-between items-center gap-4 text-sm">
                    <span>{t("upload.captcha")}</span>
                    <button type="button" aria-label={t("common.cancel")} title={t("common.cancel")} onClick={fail} className="hover:bg-surface-20 p-1 rounded-lg cursor-pointer"><X size={16} /></button>
                </div>
            )}
            <Turnstile
                siteKey={process.env.NEXT_PUBLIC_TURNSTILE_SITE_KEY!}
                options={{ appearance: "interaction-only" }}
                onBeforeInteractive={() => setInteractive(true)}
                onSuccess={finish}
                onError={fail}
                onUnsupported={fail}
            />
        </div>
    );
}
