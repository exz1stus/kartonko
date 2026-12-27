"use client";

import { FormEvent, useCallback, useEffect, useState } from "react";
import { Check, RefreshCw } from "lucide-react";
import Link from "next/link";
import BoardSearchList from "@/components/Boards/BoardSearchList";
import TagSelector from "@/components/Tags/TagSelector";
import TimeField from "@/components/TimeField";
import VisibilitySelect from "@/components/VisibilitySelect";
import { useAuth } from "@/contexts/AuthContext";
import { MessageKey, useTranslations } from "@/contexts/LocaleContext";
import { getDiscoverSyncLog, listBoards, postTagsBatch, putDiscoverSync, runDiscoverSync } from "@/lib/api/generated/client";
import { BoardResponse, DiscoverSource, DiscoverSyncEntry, DiscoverSyncLog } from "@/lib/api/generated/model";
import { imageIdPath } from "@/lib/image/imagePath";
import { list, primaryButton, secondaryButton } from "@/components/controls";

interface Props {
    source: DiscoverSource;
    /** Reads the sources again. */
    reload: () => Promise<void>;
}

const FORMATS = ["jpg", "png", "gif"];
const MAX_BACKFILL = 1000;
const HISTORY_PAGE = 20;
const REFRESH_MS = 5000;

const reasons: Record<string, MessageKey> = {
    deleted: "sync.reason.deleted",
    skipped: "sync.reason.skipped",
    include: "sync.reason.include",
    exclude: "sync.reason.exclude",
    format: "sync.reason.format",
    size: "sync.reason.size",
};

const messageOf = (cause: unknown) => cause instanceof Error ? cause.message : String(cause);

/** What a source adds to the library by itself, and what it did so far. */
export default function SyncSettings({ source, reload }: Props) {
    const { t } = useTranslations();
    const { user } = useAuth();
    const sync = source.sync;
    const [tags, setTags] = useState(sync?.tags ?? []);
    const [newTags, setNewTags] = useState<string[]>([]);
    const [board, setBoard] = useState<{ id: number; name: string } | null>(sync?.board_id ? { id: sync.board_id, name: "" } : null);
    const [visibility, setVisibility] = useState(sync?.visibility ?? (source.private ? "private" : user?.default_visibility ?? "public"));
    const [backfill, setBackfill] = useState("");
    const [minSide, setMinSide] = useState(sync?.min_side ? String(sync.min_side) : "");
    const [formats, setFormats] = useState(sync?.formats ?? []);
    const [include, setInclude] = useState(sync?.include ?? "");
    const [exclude, setExclude] = useState(sync?.exclude ?? "");
    const [saving, setSaving] = useState(false);
    const [saved, setSaved] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [log, setLog] = useState<DiscoverSyncLog | null>(null);
    const [shown, setShown] = useState(HISTORY_PAGE);

    // Only the ID of the board is stored.
    const boardId = board && !board.name ? board.id : null;
    useEffect(() => {
        if (!boardId || !user) return;
        listBoards({ user_id: user.id, limit: 100 }).then(
            (boards) => setBoard({ id: boardId, name: boards.find(({ id }) => id === boardId)?.name ?? `#${boardId}` }),
            (cause) => setError(messageOf(cause)),
        );
    }, [boardId, user]);

    const synced = !!sync;
    const loadLog = useCallback(async () => {
        if (synced) setLog(await getDiscoverSyncLog(source.id, { limit: shown }));
    }, [source.id, shown, synced]);
    useEffect(() => {
        const load = () => void loadLog().catch((cause) => setError(messageOf(cause)));
        load();
        if (!sync?.enabled) return;
        const timer = setInterval(() => {
            if (document.hidden) return;
            load();
            void reload();
        }, REFRESH_MS);
        return () => clearInterval(timer);
    }, [loadLog, reload, sync?.enabled]);

    const attempt = async (action: () => Promise<void>) => {
        if (saving) return;
        setSaving(true);
        setSaved(false);
        setError(null);
        try {
            await action();
            await reload();
        } catch (cause) {
            setError(messageOf(cause));
        } finally {
            setSaving(false);
        }
    };

    const save = (enabled: boolean) => attempt(async () => {
        if (newTags.length > 0) await postTagsBatch({ names: newTags });
        const all = [...new Set([...tags, ...newTags])];
        await putDiscoverSync(source.id, {
            enabled, tags: all, board_id: board?.id ?? 0, visibility, min_side: Number(minSide) || 0, formats, include, exclude,
            // An empty field goes on from where the sync is.
            backfill: backfill === "" ? undefined : Number(backfill),
        });
        setTags(all);
        setNewTags([]);
        setBackfill("");
        setSaved(true);
    });

    const chooseBoard = (item: BoardResponse) => {
        const chosen = board?.id !== item.id;
        setBoard(chosen ? { id: item.id, name: item.name } : null);
        // The field shows it, so the user can still share the images.
        if (chosen && item.visibility === "private") setVisibility("private");
    };

    const submit = (event: FormEvent) => {
        event.preventDefault();
        void save(sync?.enabled ?? true);
    };

    const count = (status: DiscoverSyncEntry["status"]) => log?.counts[status] ?? 0;
    const describe = (entry: DiscoverSyncEntry) =>
        entry.reason ? reasons[entry.reason] ? t(reasons[entry.reason]) : entry.reason : null;

    return (
        <div className="space-y-6 text-sm">
            <section className="space-y-3">
                <p className="text-muted-foreground">{t("sync.about")}</p>
                <div className="flex flex-wrap items-center gap-2">
                    <button type="button" disabled={saving} onClick={() => void save(!sync?.enabled)} className={sync?.enabled ? secondaryButton : primaryButton}>
                        {sync?.enabled ? t("sync.pause") : sync ? t("sync.resume") : t("sync.start")}
                    </button>
                    {sync?.enabled && (
                        <button type="button" disabled={saving} onClick={() => void attempt(() => runDiscoverSync(source.id))} className={secondaryButton}>
                            <RefreshCw size={16} />{t("sync.now")}
                        </button>
                    )}
                    {sync && (
                        <p className="text-muted-foreground text-xs">
                            {!sync.enabled ? t("sync.paused") : sync.last_at ? <>{t("sync.last")} <TimeField key={sync.last_at} time={sync.last_at} /></> : t("sync.waiting")}
                            {sync.enabled && sync.backfill > 0 && <> · {t("sync.left", { count: sync.backfill })}</>}
                        </p>
                    )}
                </div>
                {sync?.last_error && <p role="alert" className="text-red-500 break-words">{t("sync.failed", { error: sync.last_error })}</p>}
                {error && <p role="alert" className="text-red-500 break-words">{error}</p>}
            </section>

            <form onSubmit={submit} className="space-y-4">
                <label className="flex flex-col gap-1">
                    <span className="font-medium">{t("sync.backfill")}</span>
                    <input type="number" min={0} max={MAX_BACKFILL} value={backfill} onChange={(event) => setBackfill(event.target.value)} placeholder="0" className="px-3 py-2 control-shell" />
                    <span className="text-muted-foreground text-xs">{t(source.provider === "rss" ? "sync.backfillFeed" : "sync.backfillHelp", { count: MAX_BACKFILL })}</span>
                </label>
                <VisibilitySelect value={visibility} onChange={setVisibility} />
                <div className="space-y-1">
                    <span className="font-medium">{t("image.tags")}</span>
                    <TagSelector
                        tags={tags}
                        onTagsUpdate={setTags}
                        removeTag={(tag) => setTags((current) => current.filter((name) => name !== tag))}
                        newTags={newTags}
                        onNewTagsUpdate={setNewTags}
                        removeNewTag={(tag) => setNewTags((current) => current.filter((name) => name !== tag))}
                    />
                </div>
                <details>
                    <summary className="cursor-pointer"><span className="font-medium">{t("sync.board")}</span> <span className="text-muted-foreground">{board?.name || t("sync.noBoard")}</span></summary>
                    <div className="flex flex-col pt-2 h-56">
                        <BoardSearchList renderBoard={(item) => (
                            <button type="button" aria-pressed={board?.id === item.id} onClick={() => chooseBoard(item)} className="flex justify-between items-center hover:bg-surface-20 px-3 py-2 rounded-lg w-full text-left">
                                <span className="truncate">{item.name}</span>{board?.id === item.id && <Check size={16} />}
                            </button>
                        )} />
                    </div>
                </details>
                <details open={!!(minSide || formats.length || include || exclude)}>
                    <summary className="font-medium cursor-pointer">{t("sync.filters")}</summary>
                    <div className="space-y-3 pt-3">
                        <label className="flex flex-col gap-1">
                            {t("sync.include")}
                            <input value={include} onChange={(event) => setInclude(event.target.value)} placeholder={t("sync.words")} autoComplete="off" className="px-3 py-2 control-shell" />
                        </label>
                        <label className="flex flex-col gap-1">
                            {t("sync.exclude")}
                            <input value={exclude} onChange={(event) => setExclude(event.target.value)} placeholder={t("sync.words")} autoComplete="off" className="px-3 py-2 control-shell" />
                        </label>
                        <label className="flex flex-col gap-1">
                            {t("sync.minSide")}
                            <input type="number" min={0} max={20000} value={minSide} onChange={(event) => setMinSide(event.target.value)} placeholder="0" className="px-3 py-2 control-shell" />
                        </label>
                        <fieldset className="flex flex-wrap gap-4">
                            <legend className="mb-1">{t("sync.formats")}</legend>
                            {FORMATS.map((format) => (
                                <label key={format} className="inline-flex items-center gap-2 uppercase">
                                    <input
                                        type="checkbox"
                                        checked={formats.length === 0 || formats.includes(format)}
                                        onChange={(event) => {
                                            const current = formats.length ? formats : FORMATS;
                                            const next = event.target.checked ? [...current, format] : current.filter((name) => name !== format);
                                            // All of them is the same as no filter, and none would add nothing.
                                            if (next.length > 0) setFormats(next.length === FORMATS.length ? [] : next);
                                        }}
                                    />
                                    {format}
                                </label>
                            ))}
                        </fieldset>
                    </div>
                </details>
                <div className="flex items-center gap-3">
                    <button disabled={saving} className={sync ? primaryButton : secondaryButton}>{sync ? t("common.save") : t("sync.saveStart")}</button>
                    {saved && <p role="status" className="text-green-600">{t("sync.saved")}</p>}
                </div>
            </form>

            {log && (
                <section className="space-y-2">
                    <h3 className="font-medium">{t("sync.history")}</h3>
                    <p className="text-muted-foreground tabular-nums">
                        {t("sync.counts", { saved: count("saved"), filtered: count("filtered"), dismissed: count("dismissed"), failed: count("failed") })}
                        {count("review") > 0 && <> · <Link href="/inbox" className="underline">{t("sync.inInbox", { count: count("review") })}</Link></>}
                    </p>
                    {log.entries.length > 0 && (
                        <ul className={list}>
                            {log.entries.map((entry) => (
                                <li key={entry.id} className="flex items-start gap-3 px-3 py-2">
                                    <div className="flex-1 min-w-0">
                                        <p className="truncate">
                                            {t(`sync.status.${entry.status}`)}
                                            {describe(entry) && <span className="text-muted-foreground"> · {describe(entry)}</span>}
                                        </p>
                                        {entry.origin.caption && <p className="text-muted-foreground text-xs truncate">{entry.origin.caption}</p>}
                                        <p className="flex gap-3 text-muted-foreground text-xs">
                                            <TimeField time={entry.at} />
                                            {entry.status === "saved" && entry.image_id && <Link href={imageIdPath(entry.image_id)} className="underline">{t("upload.openImage")}</Link>}
                                            {entry.origin.url && <a href={entry.origin.url} target="_blank" rel="noreferrer" className="underline">{t("discover.openPost")}</a>}
                                        </p>
                                    </div>
                                </li>
                            ))}
                        </ul>
                    )}
                    {log.entries.length === shown && <button type="button" onClick={() => setShown(shown + HISTORY_PAGE)} className={secondaryButton}>{t("sync.more")}</button>}
                </section>
            )}
        </div>
    );
}
