"use client";

import { FormEvent, useEffect, useRef, useState } from "react";
import { QrCode } from "lucide-react";
import { useTranslations } from "@/contexts/LocaleContext";
import {
    deleteDiscoverTelegramLogin,
    deleteDiscoverTelegramProfile,
    getDiscoverTelegramProfile,
    postDiscoverTelegramLogin,
    postDiscoverTelegramPassword,
} from "@/lib/api/generated/client";
import { DiscoverTelegramProfile } from "@/lib/api/generated/model";
import { dangerButton, primaryButton, secondaryButton } from "@/components/controls";
import { AccountFormProps } from "../types";

/** How often to look what is needed next. The code is scanned on another device. */
const CHECK_MS = 1500;

/** Connects the Telegram account of the user, or disconnects it. */
export default function SignIn({ reload }: AccountFormProps) {
    const { t } = useTranslations();
    const [profile, setProfile] = useState<DiscoverTelegramProfile | null>(null);
    const [password, setPassword] = useState("");
    const [busy, setBusy] = useState(false);
    const [confirming, setConfirming] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const login = profile?.connected ? undefined : profile?.login;
    const active = !!login && login.status !== "failed";
    const activeRef = useRef(false);

    useEffect(() => {
        getDiscoverTelegramProfile().then(setProfile, (cause) => setError(cause instanceof Error ? cause.message : String(cause)));
    }, []);
    useEffect(() => { activeRef.current = active; }, [active]);
    // Do not leave a code behind that still signs in.
    useEffect(() => () => {
        if (activeRef.current) void deleteDiscoverTelegramLogin().catch(() => {});
    }, []);

    useEffect(() => {
        if (!active) return;
        let stopped = false;
        let timer: ReturnType<typeof setTimeout>;
        const check = async () => {
            try {
                const current = await getDiscoverTelegramProfile();
                if (stopped) return;
                setError(null);
                setProfile(current);
                if (current.connected) {
                    activeRef.current = false;
                    await reload();
                }
            } catch (cause) {
                if (!stopped) setError(cause instanceof Error ? cause.message : String(cause));
            }
            if (!stopped) timer = setTimeout(() => void check(), CHECK_MS);
        };
        timer = setTimeout(() => void check(), CHECK_MS);
        return () => {
            stopped = true;
            clearTimeout(timer);
        };
    }, [active, reload]);

    const attempt = async (action: () => Promise<void>) => {
        if (busy) return;
        setBusy(true);
        setError(null);
        try {
            await action();
        } catch (cause) {
            setError(cause instanceof Error ? cause.message : String(cause));
        }
        setBusy(false);
    };

    const start = () => attempt(async () => setProfile(await postDiscoverTelegramLogin()));
    const cancel = () => attempt(async () => {
        await deleteDiscoverTelegramLogin();
        setProfile(await getDiscoverTelegramProfile());
    });
    const enterPassword = (event: FormEvent) => {
        event.preventDefault();
        void attempt(async () => {
            setPassword("");
            setProfile(await postDiscoverTelegramPassword({ password }));
        });
    };
    const disconnect = () => attempt(async () => {
        await deleteDiscoverTelegramProfile();
        setConfirming(false);
        setProfile(await getDiscoverTelegramProfile());
        await reload();
    });

    if (!profile) return error
        ? <p role="alert" className="text-red-500 text-sm">{error}</p>
        : <p role="status" className="text-muted-foreground text-sm">{t("common.loading")}</p>;
    return (
        <div className="space-y-4 text-sm">
            {error && <p role="alert" className="text-red-500">{error}</p>}
            {profile.connected ? (
                <>
                    <p>{t("discover.profile.connected", { name: profile.username ? `${profile.name} (@${profile.username})` : profile.name })}</p>
                    <p className="text-muted-foreground">{t("discover.profile.connectedHelp")}</p>
                    {confirming ? (
                        <div role="alert" className="space-y-3">
                            <p>{t("discover.profile.disconnectWarning")}</p>
                            <div className="flex gap-2">
                                <button type="button" disabled={busy} onClick={() => void disconnect()} className={dangerButton}>{t("discover.profile.disconnect")}</button>
                                <button type="button" onClick={() => setConfirming(false)} className={secondaryButton}>{t("common.cancel")}</button>
                            </div>
                        </div>
                    ) : <button type="button" onClick={() => setConfirming(true)} className={dangerButton}>{t("discover.profile.disconnect")}</button>}
                </>
            ) : !active ? (
                <>
                    <p>{t("discover.profile.help")}</p>
                    <p className="text-muted-foreground">{t("discover.profile.access")}</p>
                    {login && <p role="alert" className="text-red-500">{login.error}</p>}
                    <button type="button" disabled={busy} onClick={() => void start()} className={primaryButton}><QrCode size={16} />{t("discover.profile.showCode")}</button>
                </>
            ) : (
                <>
                    {login.status === "waiting" && <p role="status" className="text-muted-foreground">{t("common.loading")}</p>}
                    {login.status === "qr" && (
                        <>
                            <p>{t("discover.profile.scan")}</p>
                            {/* eslint-disable-next-line @next/next/no-img-element */}
                            <img src={login.qr_code} alt={t("discover.profile.code")} className="bg-white mx-auto p-2 rounded-xl size-64 [image-rendering:pixelated]" />
                        </>
                    )}
                    {login.status === "password" && (
                        <form onSubmit={enterPassword} className="space-y-3">
                            <label className="flex flex-col gap-2">
                                <span>{t("discover.profile.password")}</span>
                                <input autoFocus type="password" autoComplete="off" value={password} onChange={(event) => setPassword(event.target.value)} className="px-3 py-2 w-full control-shell" />
                            </label>
                            {login.wrong_password && <p role="alert" className="text-red-500">{t("discover.profile.wrongPassword")}</p>}
                            <button disabled={busy || !password} className={primaryButton}>{t("discover.profile.continue")}</button>
                        </form>
                    )}
                    <button type="button" onClick={() => void cancel()} className={secondaryButton}>{t("common.cancel")}</button>
                </>
            )}
        </div>
    );
}
