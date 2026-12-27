"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { ArrowLeft, X } from "lucide-react";
import { useTranslations } from "@/contexts/LocaleContext";
import { deleteDiscoverSource, putDiscoverFeed } from "@/lib/api/generated/client";
import { DiscoverFeed, DiscoverSource } from "@/lib/api/generated/model";
import FeedSources from "./FeedSources";
import { integrations } from "./integrations";
import { Account, Integration, Provider } from "./integrations/types";
import IntegrationSection from "./IntegrationSection";
import SyncSettings from "./SyncSettings";
import { iconButton } from "@/components/controls";

interface Props {
    feed: DiscoverFeed;
    sources: DiscoverSource[];
    onRenamed: (feed: DiscoverFeed) => void;
    onAdded: (source: DiscoverSource) => void;
    reload: () => Promise<void>;
    onClose: () => void;
}

/** What is open instead of the overview. */
interface Page {
    integration: Integration;
    /** Without one, it is the account. */
    provider?: Provider;
}

const messageOf = (cause: unknown) => cause instanceof Error ? cause.message : String(cause);

/** Menu to name the feed and to choose what it is made of. */
export default function ConstructFeed({ feed, sources, onRenamed, onAdded, reload, onClose }: Props) {
    const { t } = useTranslations();
    const dialogRef = useRef<HTMLDialogElement>(null);
    const [name, setName] = useState(feed.name);
    const [page, setPage] = useState<Page | null>(null);
    const [syncingId, setSyncingId] = useState<number | null>(null);
    const syncing = sources.find(({ id }) => id === syncingId);
    const [accounts, setAccounts] = useState<Partial<Record<Integration["id"], Account>>>({});
    // Shown here, because the dialog covers toasts.
    const [error, setError] = useState<string | null>(null);

    useEffect(() => dialogRef.current?.showModal(), []);
    const back = useCallback(() => {
        setPage(null);
        setSyncingId(null);
    }, []);
    const open = (next: Page) => {
        setError(null);
        setPage(next);
    };

    // Again after every page, because an account can be connected there.
    useEffect(() => {
        if (page) return;
        for (const { id, account } of integrations) {
            account?.load().then((loaded) => setAccounts((current) => ({ ...current, [id]: loaded })), (cause) => setError(messageOf(cause)));
        }
    }, [page]);

    const attempt = async (action: () => Promise<void>) => {
        setError(null);
        try {
            await action();
        } catch (cause) {
            setError(messageOf(cause));
        }
    };

    const rename = () => attempt(async () => {
        if (name.trim() === feed.name) return;
        const renamed = await putDiscoverFeed({ name });
        setName(renamed.name);
        onRenamed(renamed);
    });

    // Reads all of them again, because a duplicate may be shown instead now.
    const remove = (source: DiscoverSource) => attempt(async () => {
        await deleteDiscoverSource(source.id);
        await reload();
    });

    const AccountForm = page?.integration.account?.Form;
    return (
        <dialog
            ref={dialogRef}
            aria-label={t("discover.construct")}
            onClose={onClose}
            onClick={(event) => event.target === dialogRef.current && dialogRef.current.close()}
            className="open:flex flex-col bg-surface-0 backdrop:bg-black/70 m-auto border border-surface-20 rounded-2xl w-[min(34rem,95vw)] h-[min(46rem,88dvh)] max-h-none overflow-hidden text-foreground"
        >
            <header className="flex items-center gap-2 px-4 border-surface-20 border-b h-14 shrink-0">
                {(page || syncing) && <button type="button" aria-label={t("discover.back")} title={t("discover.back")} onClick={back} className={`-ml-1 ${iconButton}`}><ArrowLeft size={18} /></button>}
                <h2 className="min-w-0 font-medium truncate">
                    {syncing ? syncing.title : !page ? t("discover.construct") : page.provider ? t(`discover.${page.provider.kind}`) : t(`discover.${page.integration.id}`)}
                    {page?.provider && <span className="ml-2 font-normal text-muted-foreground text-sm">{t(`discover.${page.integration.id}`)}</span>}
                </h2>
                <button type="button" aria-label={t("discover.close")} title={t("discover.close")} onClick={() => dialogRef.current?.close()} className={`-mr-1 ml-auto ${iconButton}`}><X size={18} /></button>
            </header>
            <div className="flex-1 p-4 min-h-0 overflow-y-auto overscroll-contain [scrollbar-width:thin]">
                {error && <p role="alert" className="mb-4 text-red-500 text-sm">{error}</p>}
                {syncing ? <SyncSettings key={syncing.id} source={syncing} reload={reload} />
                    : page?.provider ? <page.provider.Form kind={page.provider.kind} sources={sources} onAdded={onAdded} reload={reload} onDone={back} />
                    : AccountForm ? <AccountForm reload={reload} />
                    : (
                        <div className="space-y-6">
                            <form onSubmit={(event) => { event.preventDefault(); void rename(); }}>
                                <label className="flex flex-col gap-2 text-sm">
                                    <span className="font-medium">{t("discover.feedName")}</span>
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
                                <h3 className="font-medium text-sm">{t("discover.inFeed")}</h3>
                                <FeedSources sources={sources} onRemove={remove} onSync={(source) => { setError(null); setSyncingId(source.id); }} />
                            </section>
                            <section className="space-y-2">
                                <h3 className="font-medium text-sm">{t("discover.addToFeed")}</h3>
                                <div className="space-y-3">
                                    {integrations.map((integration) => (
                                        <IntegrationSection
                                            key={integration.id}
                                            integration={integration}
                                            account={accounts[integration.id]}
                                            available={feed.providers}
                                            onProvider={(provider) => open({ integration, provider })}
                                            onAccount={() => open({ integration })}
                                        />
                                    ))}
                                </div>
                            </section>
                        </div>
                    )}
            </div>
        </dialog>
    );
}
