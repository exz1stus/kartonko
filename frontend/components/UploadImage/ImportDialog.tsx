"use client";

import { FormEvent, useState } from "react";
import { Check, Link2, X } from "lucide-react";
import { Dialog } from "radix-ui";
import TagSelector from "@/components/Tags/TagSelector";
import { Button } from "@/components/ui/button";
import VisibilitySelect from "@/components/VisibilitySelect";
import { useAuth } from "@/contexts/AuthContext";
import { useTranslations } from "@/contexts/LocaleContext";
import useDuplicateDialog from "@/hooks/useDuplicateDialog";
import ApiError from "@/lib/api/error";
import { importImage, postDiscoverSource, postTagsBatch, readImportPage } from "@/lib/api/generated/client";
import { AccessVisibility, ImageDuplicate, ImageDuplicateError, ImportPage } from "@/lib/api/generated/model";

const messageOf = (cause: unknown) => cause instanceof Error ? cause.message : String(cause);

/** Adds images by the address of an image or of a page. */
export default function ImportDialog({ className }: { className?: string }) {
    const { t } = useTranslations();
    const { user } = useAuth();
    const confirmDifferent = useDuplicateDialog();
    const [open, setOpen] = useState(false);
    const [address, setAddress] = useState("");
    const [page, setPage] = useState<ImportPage | null>(null);
    const [selected, setSelected] = useState<string[]>([]);
    const [tags, setTags] = useState<string[]>([]);
    const [newTags, setNewTags] = useState<string[]>([]);
    const [visibility, setVisibility] = useState<AccessVisibility | null>(null);
    const [busy, setBusy] = useState(false);
    const [status, setStatus] = useState<string | null>(null);
    const [error, setError] = useState<string | null>(null);

    const attempt = async (action: () => Promise<void>) => {
        if (busy) return;
        setBusy(true);
        setStatus(null);
        setError(null);
        try {
            await action();
        } catch (cause) {
            setError(messageOf(cause));
        } finally {
            setBusy(false);
        }
    };

    const read = (event: FormEvent) => {
        event.preventDefault();
        void attempt(async () => {
            setPage(null);
            const found = await readImportPage({ url: address.trim() });
            setPage(found);
            setSelected(found.images.length === 1 ? [found.images[0].url] : []);
        });
    };

    const save = () => attempt(async () => {
        if (!page) return;
        if (newTags.length > 0) await postTagsBatch({ names: newTags });
        const all = [...new Set([...tags, ...newTags])];
        setTags(all);
        setNewTags([]);
        let saved = 0;
        let existing = 0;
        const failed: string[] = [];
        const similar: { url: string; duplicates: ImageDuplicate[] }[] = [];
        const errors = new Set<string>();
        const add = async (url: string, notDuplicateOf?: number[]) => {
            try {
                const result = await importImage({
                    url, page_url: page.url, page_title: page.title, tags: all,
                    visibility: visibility ?? undefined, not_duplicate_of: notDuplicateOf,
                });
                if (result.existing) existing++;
                else saved++;
            } catch (cause) {
                const duplicates = cause instanceof ApiError && cause.status === 409 ? (cause.data as ImageDuplicateError).duplicates : undefined;
                if (duplicates?.length && !notDuplicateOf) {
                    similar.push({ url, duplicates });
                    return;
                }
                failed.push(url);
                errors.add(messageOf(cause));
            }
        };
        for (const [index, url] of selected.entries()) {
            setStatus(t("discover.saving", { done: index, total: selected.length }));
            await add(url);
        }
        // Questions come last, so that nothing waits for an answer.
        for (const { url, duplicates } of similar) {
            if (await confirmDifferent(url, duplicates)) await add(url, duplicates.map(({ image }) => image.id));
        }
        setSelected(failed);
        setStatus([
            saved > 0 && t("discover.saved", { count: saved }),
            existing > 0 && t("discover.existing", { count: existing }),
        ].filter(Boolean).join(". ") || null);
        if (failed.length > 0) setError(t("discover.failed", { count: failed.length, error: [...errors].join(", ") }));
    });

    const follow = () => attempt(async () => {
        if (!page) return;
        const source = await postDiscoverSource({ provider: "rss", ref: page.feed });
        setStatus(t("import.followed", { name: source.title }));
    });

    return (
        <Dialog.Root open={open} onOpenChange={(next) => !busy && setOpen(next)}>
            <Dialog.Trigger className={className}><Link2 /> {t("import.open")}</Dialog.Trigger>
            <Dialog.Portal>
                <Dialog.Overlay className="z-50 fixed inset-0 bg-black/55" />
                <Dialog.Content className="top-1/2 left-1/2 z-50 fixed flex flex-col gap-4 bg-background shadow-2xl p-5 border rounded-xl w-[min(44rem,calc(100vw-2rem))] max-h-[90dvh] overflow-y-auto text-foreground text-base -translate-x-1/2 -translate-y-1/2">
                    <div className="flex justify-between items-center">
                        <Dialog.Title className="font-semibold text-lg">{t("import.title")}</Dialog.Title>
                        <Dialog.Close asChild><Button variant="ghost" size="icon-sm" aria-label={t("common.cancel")}><X /></Button></Dialog.Close>
                    </div>
                    <Dialog.Description className="text-muted-foreground text-sm">{t("import.about")}</Dialog.Description>
                    <form onSubmit={read} className="flex gap-2">
                        <input autoFocus required value={address} onChange={(event) => setAddress(event.target.value)} aria-label={t("import.address")} placeholder="https://" inputMode="url" autoComplete="off" spellCheck={false} className="flex-1 px-3 py-2 min-w-0 control-shell" />
                        <Button disabled={busy || !address.trim()}>{t("import.find")}</Button>
                    </form>
                    {page && page.images.length > 0 && <>
                        <div className="flex justify-between items-center text-sm">
                            <p className="min-w-0 truncate">{page.title}</p>
                            {page.images.length > 1 && (
                                <button type="button" disabled={busy} onClick={() => setSelected(selected.length === page.images.length ? [] : page.images.map(({ url }) => url))} className="underline shrink-0">
                                    {t(selected.length === page.images.length ? "import.selectNone" : "import.selectAll")}
                                </button>
                            )}
                        </div>
                        <ul className="gap-2 grid grid-cols-3 sm:grid-cols-5 max-h-[40dvh] overflow-y-auto shrink-0">
                            {page.images.map(({ url, width, height }) => {
                                const active = selected.includes(url);
                                return (
                                    <li key={url}>
                                        <button type="button" disabled={busy} aria-pressed={active} title={url} onClick={() => setSelected(active ? selected.filter((item) => item !== url) : [...selected, url])} className={`relative w-full aspect-square overflow-hidden rounded-lg border-2 bg-surface-10 ${active ? "border-primary-0" : "border-transparent"}`}>
                                            {/* eslint-disable-next-line @next/next/no-img-element */}
                                            <img src={url} alt="" loading="lazy" referrerPolicy="no-referrer" className="w-full h-full object-contain" />
                                            {active && <span className="top-1 right-1 absolute bg-primary-0 p-1 rounded-full text-primary-foreground"><Check size={12} /></span>}
                                            {width > 0 && height > 0 && <span className="bottom-1 left-1 absolute bg-black/60 px-1 rounded text-white text-xs tabular-nums">{width}×{height}</span>}
                                        </button>
                                    </li>
                                );
                            })}
                        </ul>
                        <TagSelector
                            tags={tags}
                            onTagsUpdate={setTags}
                            removeTag={(tag) => setTags((current) => current.filter((name) => name !== tag))}
                            newTags={newTags}
                            onNewTagsUpdate={setNewTags}
                            removeNewTag={(tag) => setNewTags((current) => current.filter((name) => name !== tag))}
                        />
                        <VisibilitySelect value={visibility ?? user?.default_visibility ?? "private"} onChange={setVisibility} />
                    </>}
                    {status && <p role="status" className="text-sm">{status}</p>}
                    {error && <p role="alert" className="text-red-500 text-sm break-words">{error}</p>}
                    {busy && !status && <p role="status" className="text-muted-foreground text-sm">{t("common.loading")}</p>}
                    {page && (
                        <div className="flex flex-wrap gap-2">
                            {page.images.length > 0 && <Button disabled={busy || selected.length === 0} onClick={() => void save()}>{t("discover.save", { count: selected.length })}</Button>}
                            {page.feed && <Button variant="outline" disabled={busy} title={t("import.followHelp")} onClick={() => void follow()}>{t("import.follow")}</Button>}
                        </div>
                    )}
                </Dialog.Content>
            </Dialog.Portal>
        </Dialog.Root>
    );
}
