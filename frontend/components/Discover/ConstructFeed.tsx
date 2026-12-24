"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { ArrowLeft, ChevronRight, UserRound, X } from "lucide-react";
import { useTranslations } from "@/contexts/LocaleContext";
import { deleteDiscoverSource, getDiscoverTelegramProfile, putDiscoverFeed } from "@/lib/api/generated/client";
import { DiscoverFeed, DiscoverSource, DiscoverTelegramProfile } from "@/lib/api/generated/model";
import { providers } from "./providers";
import SourceIcon from "./SourceIcon";
import TelegramProfile from "./TelegramProfile";

interface Props {
    feed: DiscoverFeed;
    sources: DiscoverSource[];
    onRenamed: (feed: DiscoverFeed) => void;
    onAdded: (source: DiscoverSource) => void;
    onRemoved: (source: DiscoverSource) => void;
    reload: () => Promise<void>;
    onClose: () => void;
}

/** Menu to name the feed and to choose what it is made of. */
export default function ConstructFeed({ feed, sources, onRenamed, onAdded, onRemoved, reload, onClose }: Props) {
    const { t } = useTranslations();
    const dialogRef = useRef<HTMLDialogElement>(null);
    const [name, setName] = useState(feed.name);
    const [openKind, setOpenKind] = useState<string | null>(null);
    const [profile, setProfile] = useState<DiscoverTelegramProfile | null>(null);
    const [profileOpen, setProfileOpen] = useState(false);
    const [confirming, setConfirming] = useState<number | null>(null);
    // Shown here, because the dialog covers toasts.
    const [error, setError] = useState<string | null>(null);
    const open = providers.find(({ kind }) => kind === openKind);

    useEffect(() => dialogRef.current?.showModal(), []);
    const back = useCallback(() => {
        setOpenKind(null);
        setProfileOpen(false);
    }, []);

    useEffect(() => {
        getDiscoverTelegramProfile().then(setProfile, (cause) => setError(cause instanceof Error ? cause.message : String(cause)));
    }, []);

    const attempt = async (action: () => Promise<void>) => {
        setError(null);
        try {
            await action();
        } catch (cause) {
            setError(cause instanceof Error ? cause.message : String(cause));
        }
    };

    const rename = () => attempt(async () => {
        if (name.trim() === feed.name) return;
        const renamed = await putDiscoverFeed({ name });
        setName(renamed.name);
        onRenamed(renamed);
    });

    const remove = (source: DiscoverSource) => attempt(async () => {
        await deleteDiscoverSource(source.id);
        setConfirming(null);
        onRemoved(source);
    });

    return (
        <dialog
            ref={dialogRef}
            aria-label={t("discover.construct")}
            onClose={onClose}
            onClick={(event) => event.target === dialogRef.current && dialogRef.current.close()}
            className="bg-surface-0 backdrop:bg-black/70 m-auto border border-surface-20 rounded-2xl w-[min(32rem,95vw)] max-h-[85vh] text-foreground"
        >
            <div className="flex flex-col gap-4 p-4">
                <div className="flex items-center gap-2">
                    {(open || profileOpen) && <button type="button" aria-label={t("discover.back")} title={t("discover.back")} onClick={back} className="hover:bg-surface-20 p-1 rounded-lg cursor-pointer"><ArrowLeft size={18} /></button>}
                    <h2 className="font-semibold text-lg">{open ? t(`discover.${open.kind}`) : t(profileOpen ? "discover.profile" : "discover.construct")}</h2>
                    <button type="button" aria-label={t("discover.close")} title={t("discover.close")} onClick={() => dialogRef.current?.close()} className="hover:bg-surface-20 ml-auto p-1 rounded-lg cursor-pointer"><X size={18} /></button>
                </div>
                {error && <p role="alert" className="text-red-500 text-sm">{error}</p>}
                {open ? <open.Form kind={open.kind} sources={sources} onAdded={onAdded} reload={reload} onDone={back} />
                    : profileOpen && profile ? <TelegramProfile profile={profile} onChanged={setProfile} reload={reload} /> : (
                    <>
                        <form onSubmit={(event) => { event.preventDefault(); void rename(); }}>
                            <label className="block space-y-1 text-sm">
                                <span>{t("discover.feedName")}</span>
                                <input
                                    value={name}
                                    onChange={(event) => setName(event.target.value)}
                                    onBlur={() => void rename()}
                                    placeholder={t("discover.defaultName")}
                                    maxLength={40}
                                    autoComplete="off"
                                    className="px-3 py-2 w-full control-shell"
                                />
                            </label>
                        </form>
                        <section className="space-y-2">
                            <h3 className="text-muted-foreground text-sm">{t("discover.inFeed")}</h3>
                            {sources.length === 0 && <p className="text-sm">{t("discover.nothingAdded")}</p>}
                            <ul className="space-y-1">
                                {sources.map((source) => {
                                    const provider = providers.find(({ kind }) => kind === source.provider);
                                    const label = t("discover.remove", { name: source.title });
                                    return (
                                        <li key={source.id} className="px-3 py-2 border border-surface-20 rounded-xl">
                                            <div className="flex items-center gap-3">
                                                <SourceIcon source={source} className="size-8" />
                                                <span className="min-w-0">
                                                    <span className="block truncate">{source.title}</span>
                                                    {provider && <span className="block text-muted-foreground text-xs">{t(`discover.${provider.kind}`)}</span>}
                                                </span>
                                                <button type="button" aria-label={label} title={label} onClick={() => provider?.removeWarning ? setConfirming(source.id) : void remove(source)} className="hover:bg-surface-20 ml-auto p-1 rounded-lg cursor-pointer"><X size={16} /></button>
                                            </div>
                                            {confirming === source.id && (
                                                <div role="alert" className="space-y-2 mt-2 text-sm">
                                                    <p>{t(provider!.removeWarning!)}</p>
                                                    <div className="flex gap-4">
                                                        <button type="button" onClick={() => void remove(source)} className="text-red-500 underline cursor-pointer">{t("common.remove")}</button>
                                                        <button type="button" onClick={() => setConfirming(null)} className="underline cursor-pointer">{t("common.cancel")}</button>
                                                    </div>
                                                </div>
                                            )}
                                        </li>
                                    );
                                })}
                            </ul>
                        </section>
                        <section className="space-y-2">
                            <h3 className="text-muted-foreground text-sm">{t("discover.addToFeed")}</h3>
                            {providers.filter(({ kind, needsProfile }) => !needsProfile || feed.providers.includes(kind)).map(({ kind, icon: Icon }) => {
                                const available = feed.providers.includes(kind);
                                return (
                                    <button key={kind} type="button" disabled={!available} onClick={() => { setError(null); setOpenKind(kind); }} className="flex items-center gap-3 enabled:hover:bg-surface-20 disabled:opacity-50 px-3 py-2 border border-surface-30 rounded-xl w-full text-left enabled:cursor-pointer">
                                        <Icon size={20} className="shrink-0" />
                                        <span>
                                            <span className="block">{t(`discover.${kind}`)}</span>
                                            <span className="block text-muted-foreground text-xs">{available ? t(`discover.${kind}.about`) : t("discover.notSetUp")}</span>
                                        </span>
                                        <ChevronRight size={16} className="ml-auto shrink-0" />
                                    </button>
                                );
                            })}
                            {profile && (
                                <button type="button" disabled={!profile.available} onClick={() => { setError(null); setProfileOpen(true); }} className="flex items-center gap-3 enabled:hover:bg-surface-20 disabled:opacity-50 px-3 py-2 border border-surface-30 border-dashed rounded-xl w-full text-left enabled:cursor-pointer">
                                    <UserRound size={20} className="shrink-0" />
                                    <span>
                                        <span className="block">{t("discover.profile")}</span>
                                        <span className="block text-muted-foreground text-xs">{!profile.available ? t("discover.notSetUp") : profile.connected ? t("discover.profile.connected", { name: profile.name }) : t("discover.profile.about")}</span>
                                    </span>
                                    <ChevronRight size={16} className="ml-auto shrink-0" />
                                </button>
                            )}
                        </section>
                    </>
                )}
            </div>
        </dialog>
    );
}
