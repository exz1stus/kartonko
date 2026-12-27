"use client";
import React, { useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from "react";
import { useDebouncedCallback } from "use-debounce";
import { LoaderCircle, Search, X } from "lucide-react";
import { useTranslations } from "@/contexts/LocaleContext";
import ProfileImage from "@/components/ProfileImage";
import useFilterValues, { FilterValue, isListed, ListedKey } from "@/hooks/useFilterValues";
import { canDropImage, prepareDroppedImage, SimilarImage } from "@/lib/image/similar";
import { SearchQuery } from "@/lib/query";
import {
    activeTerm,
    addFilter,
    completeTerm,
    continuesFilter,
    Draft,
    extractFilters,
    Filter,
    FilterKey,
    filterLabel,
    formatFilter,
    fromQuery,
    insertKey,
    suggestKeys,
    toQuery,
} from "@/lib/searchLanguage";
import { cn } from "@/lib/utils";

interface Props {
    initialQuery?: SearchQuery;
    /** Image to start with, or "failed" if it could not be prepared. */
    initialSimilar?: SimilarImage | "failed";
    /** Also gets the image that the query compares with. */
    onQueryChange: (query: SearchQuery, similar?: SimilarImage) => void;
    className?: string;
}

type Suggestion = { type: "key"; key: FilterKey } | ({ type: "value"; key: ListedKey } & FilterValue);

const emptyDraft: Draft = { value: "", caret: 0 };

const ImageSearch: React.FC<Props> = ({ initialQuery = {}, initialSimilar, onQueryChange, className }) => {
    const { t } = useTranslations();
    const listId = useId();
    const inputRef = useRef<HTMLInputElement>(null);
    const [initial] = useState(() => fromQuery(initialQuery));
    const [filters, setFilters] = useState<Filter[]>(initial.filters);
    const [draft, setDraft] = useState<Draft>(initial.draft);
    const [open, setOpen] = useState(false);
    const [similar, setSimilar] = useState<SimilarImage | null>(initialSimilar && initialSimilar !== "failed" ? initialSimilar : null);
    const [drop, setDrop] = useState<"over" | "loading" | "failed" | null>(initialSimilar === "failed" ? "failed" : null);
    const dropId = useRef(0);
    // Index picked with the arrow keys; null leaves the default choice.
    const [picked, setPicked] = useState<number | null>(null);

    const userId = initialQuery.user_id;
    const queryKey = useMemo(() => {
        const query = toQuery(filters, draft);
        if (similar) query.similar = similar.vector;
        // An explicit user: filter wins over the page's own user.
        return JSON.stringify(userId && !query.username && !/(^|[^!])\buser:/.test(query.filter ?? "") ? { ...query, user_id: userId } : query);
    }, [filters, draft, similar, userId]);
    const sentKey = useRef(queryKey);
    const sendQuery = useDebouncedCallback((key: string) => {
        if (key === sentKey.current) return;
        sentKey.current = key;
        onQueryChange(JSON.parse(key) as SearchQuery, similar ?? undefined);
    }, 200);
    useEffect(() => sendQuery(queryKey), [queryKey, sendQuery]);

    const active = activeTerm(draft);
    const typed = active?.value ?? "";
    // Tags, users and boards are listed right away, images once a name is started.
    const listedKey = open && active && isListed(active.key) && (active.key !== "prefix" || typed) ? active.key : null;
    const { values, settled } = useFilterValues(listedKey, typed);

    const used = new Set(filters.map((filter) => formatFilter(filter)));
    const keys = suggestKeys(draft).map((key): Suggestion => ({ type: "key", key }));
    // After an operator either a value or another key can follow.
    const suggestions: Suggestion[] = listedKey
        ? [...values
            .filter(({ value }) => !used.has(formatFilter({ key: listedKey, value })))
            .sort((a, b) => Number(b.value === typed) - Number(a.value === typed))
            .map((item): Suggestion => ({ type: "value", key: listedKey, ...item })), ...keys]
        : keys;
    const showList = open && suggestions.length > 0;
    const showEmpty = listedKey !== null && settled && suggestions.length === 0;
    // Enter must still finish plain text and a prefix as typed, so those have
    // no default choice.
    const highlighted = !showList ? -1
        : picked !== null && picked < suggestions.length ? picked
        : typed && listedKey && listedKey !== "prefix" ? 0 : -1;

    // React moves the caret to the end when the value is set from code.
    useLayoutEffect(() => {
        const input = inputRef.current;
        if (input && document.activeElement === input && input.selectionStart === input.selectionEnd && input.selectionStart !== draft.caret)
            input.setSelectionRange(draft.caret, draft.caret);
    }, [draft]);

    const update = (next: Draft, all = false) => {
        const extracted = extractFilters(next, all);
        if (extracted.filters.length) {
            setFilters((current) => extracted.filters.reduce(addFilter, current));
            // Show the results instead of the filter names.
            if (extracted.draft.value === "") setOpen(false);
        }
        setDraft(extracted.draft);
        setPicked(null);
    };

    const accept = (suggestion: Suggestion) => {
        if (suggestion.type === "key") {
            setDraft(insertKey(draft, suggestion.key));
        } else {
            const completed = completeTerm(draft, suggestion.value);
            setFilters((current) => completed.filters.reduce(addFilter, current));
            setDraft(completed.draft);
        }
        setPicked(null);
        setOpen(suggestion.type === "key");
        inputRef.current?.focus();
    };

    const removeFilter = (filter: Filter) => {
        setFilters((current) => current.filter((item) => item !== filter));
        inputRef.current?.focus();
    };

    const removeSimilar = () => {
        dropId.current++;
        setSimilar(null);
        setDrop(null);
        inputRef.current?.focus();
    };

    const onDrop = async (event: React.DragEvent) => {
        if (!canDropImage(event.dataTransfer)) return;
        event.preventDefault();
        event.stopPropagation();
        const id = ++dropId.current;
        setDrop("loading");
        setOpen(false);
        try {
            const prepared = await prepareDroppedImage(event.dataTransfer);
            // A later drop or clearing the bar wins.
            if (id !== dropId.current) return;
            setSimilar(prepared);
            setDrop(null);
        } catch (error) {
            console.error("Could not search by image:", error);
            if (id === dropId.current) setDrop("failed");
        }
    };

    const clear = () => {
        dropId.current++;
        setSimilar(null);
        setDrop(null);
        setFilters([]);
        setDraft(emptyDraft);
        setPicked(null);
        inputRef.current?.focus();
    };

    const onChange = (event: React.ChangeEvent<HTMLInputElement>) => {
        const { value, selectionStart } = event.target;
        const pasted = (event.nativeEvent as InputEvent).inputType === "insertFromPaste";
        setOpen(true);
        if (drop === "failed") setDrop(null);
        const last = filters.at(-1);
        if (last && draft.value === "" && continuesFilter(last, value)) {
            // The filter became a chip too early: `tag:cat` and then `|dog`.
            const text = formatFilter(last) + value;
            setFilters(filters.slice(0, -1));
            setDraft({ value: text, caret: text.length });
            setPicked(null);
            return;
        }
        update({ value, caret: selectionStart ?? value.length }, pasted);
    };

    const onKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
        if (event.nativeEvent.isComposing) return;
        const { selectionStart, selectionEnd } = event.currentTarget;
        switch (event.key) {
            case "ArrowDown":
            case "ArrowUp": {
                if (!suggestions.length) return;
                event.preventDefault();
                if (!showList) return setOpen(true);
                const count = suggestions.length;
                if (event.key === "ArrowDown") setPicked((highlighted + 1) % count);
                else setPicked(highlighted <= 0 ? count - 1 : highlighted - 1);
                return;
            }
            case "Tab": {
                if (event.shiftKey) return;
                // Tab completes what was typed; in an empty bar it moves focus on.
                const choice = suggestions[highlighted] ?? (showList && draft.value.trim() ? suggestions[0] : undefined);
                if (choice) {
                    event.preventDefault();
                    accept(choice);
                } else if (typed) {
                    event.preventDefault();
                    update(draft, true);
                }
                return;
            }
            case "Enter":
                event.preventDefault();
                if (highlighted >= 0) return accept(suggestions[highlighted]);
                update(draft, true);
                setOpen(false);
                return;
            case "Escape":
                event.preventDefault();
                if (showList || showEmpty) setOpen(false);
                else setDraft(emptyDraft);
                return;
            case "Backspace": {
                const last = filters.at(-1);
                if ((!last && !similar) || selectionStart !== 0 || selectionEnd !== 0) return;
                event.preventDefault();
                if (!last) return removeSimilar();
                setFilters(filters.slice(0, -1));
                if (event.ctrlKey || event.metaKey) return;
                const text = formatFilter(last);
                setDraft({ value: draft.value ? `${text} ${draft.value}` : text, caret: text.length });
                setOpen(true);
                return;
            }
        }
    };

    const isEmpty = filters.length === 0 && draft.value === "" && !similar && !drop;

    return (
        <div className={cn("interface-opacity-group", className)}>
            <div
                className="relative"
                role="search"
                onDragOver={(event) => {
                    if (!canDropImage(event.dataTransfer)) return;
                    event.preventDefault();
                    event.stopPropagation();
                    event.dataTransfer.dropEffect = "copy";
                    setDrop("over");
                }}
                onDragLeave={(event) => {
                    if (!event.currentTarget.contains(event.relatedTarget as Node)) setDrop((current) => current === "over" ? null : current);
                }}
                onDrop={onDrop}
            >
                <div
                    className={cn("control-shell flex min-h-11 cursor-text items-center gap-2 px-3", drop === "over" && "ring-2 ring-primary-0")}
                    onMouseDown={(event) => {
                        if (event.target instanceof Element && event.target.closest("input, button")) return;
                        event.preventDefault();
                        inputRef.current?.focus();
                    }}
                >
                    {drop === "loading"
                        ? <LoaderCircle aria-hidden="true" size={18} className="shrink-0 animate-spin text-[var(--control-placeholder)]" />
                        : <Search aria-hidden="true" size={18} className="shrink-0 text-[var(--control-placeholder)]" />}
                    <div className="flex min-w-0 flex-1 flex-wrap items-center gap-1.5 py-1.5">
                        {similar && (
                            <span className="control-tag inline-flex items-center rounded-full py-0.5 pr-1 pl-1 text-sm">
                                {/* eslint-disable-next-line @next/next/no-img-element */}
                                <img src={similar.preview} alt="" className="mr-1.5 size-6 rounded-full object-cover" />
                                {t("search.similar")}
                                <button
                                    type="button"
                                    onClick={removeSimilar}
                                    aria-label={t("search.removeFilter", { filter: t("search.similar") })}
                                    className="ml-1 flex size-5 shrink-0 items-center justify-center control-clear rounded-full text-[var(--control-placeholder)] transition-colors"
                                >
                                    <X aria-hidden="true" size={13} />
                                </button>
                            </span>
                        )}
                        {filters.map((filter) => {
                            const { label, value } = filterLabel(filter);
                            return <span key={formatFilter(filter)} className="control-tag inline-flex max-w-full items-center rounded-full py-0.5 pr-1 pl-2.5 text-sm">
                                {label && <span className="shrink-0 opacity-60">{label}</span>}
                                <span className="truncate" title={formatFilter(filter)}>{value}</span>
                                <button
                                    type="button"
                                    onClick={() => removeFilter(filter)}
                                    aria-label={t("search.removeFilter", { filter: formatFilter(filter) })}
                                    className="ml-1 flex size-5 shrink-0 items-center justify-center control-clear rounded-full text-[var(--control-placeholder)] transition-colors"
                                >
                                    <X aria-hidden="true" size={13} />
                                </button>
                            </span>;
                        })}
                        <input
                            ref={inputRef}
                            type="text"
                            role="combobox"
                            enterKeyHint="search"
                            className="min-w-32 flex-1 py-1 text-base"
                            value={draft.value}
                            onChange={onChange}
                            onSelect={(event) => {
                                const caret = event.currentTarget.selectionStart ?? 0;
                                setDraft((current) => current.caret === caret ? current : { ...current, caret });
                            }}
                            onKeyDown={onKeyDown}
                            onFocus={() => setOpen(true)}
                            onClick={() => setOpen(true)}
                            onBlur={() => { setOpen(false); setPicked(null); }}
                            placeholder={drop === "over" ? t("search.dropImage") : drop === "failed" ? t("search.similarFailed") : filters.length || similar ? "" : t("search.images")}
                            aria-label={t("search.images")}
                            aria-autocomplete="list"
                            aria-expanded={showList}
                            aria-controls={listId}
                            aria-activedescendant={highlighted >= 0 ? `${listId}-${highlighted}` : undefined}
                            autoComplete="off"
                            autoCapitalize="none"
                            spellCheck={false}
                        />
                    </div>
                    <button
                        type="button"
                        disabled={isEmpty}
                        onClick={clear}
                        aria-label={t("search.clear")}
                        className="control-clear flex size-7 shrink-0 items-center justify-center rounded-md text-[var(--control-placeholder)] transition-colors disabled:invisible"
                    >
                        <X aria-hidden="true" size={16} />
                    </button>
                </div>
                <ul
                    id={listId}
                    role="listbox"
                    aria-label={t("search.suggestions")}
                    hidden={!showList}
                    className="control-suggestions absolute top-full right-0 left-0 z-50 mt-1 max-h-72 overflow-y-auto rounded-lg py-1 text-sm shadow-lg"
                >
                    {showList && suggestions.map((suggestion, index) => (
                        <li
                            key={suggestion.type === "key" ? suggestion.key : `${suggestion.key}:${suggestion.value}`}
                            id={`${listId}-${index}`}
                            role="option"
                            aria-selected={index === highlighted}
                            // Keeps focus in the input.
                            onMouseDown={(event) => { event.preventDefault(); accept(suggestion); }}
                            className={cn(
                                "flex cursor-pointer items-center gap-3 px-4 py-2 transition-colors",
                                index === highlighted && "bg-[color-mix(in_srgb,var(--control-foreground)_12%,transparent)]",
                            )}
                        >
                            {suggestion.type === "key" ? <>
                                <span className="w-24 shrink-0 font-medium">{suggestion.key}:</span>
                                <span className="min-w-0 truncate opacity-60">{t(`search.filter.${suggestion.key}`)}</span>
                            </> : <>
                                {suggestion.picture !== undefined && (
                                    <ProfileImage src={suggestion.picture} size={20} className="size-5 shrink-0 rounded-full object-cover" />
                                )}
                                {suggestion.imageHash && (
                                    // eslint-disable-next-line @next/next/no-img-element
                                    <img
                                        src={`/apilocal/image/hash/${encodeURIComponent(suggestion.imageHash)}/thumb`}
                                        alt=""
                                        className="size-9 shrink-0 rounded object-cover"
                                    />
                                )}
                                <span className="min-w-0 flex-1 truncate" title={suggestion.value}>{suggestion.label ?? suggestion.value}</span>
                                {suggestion.count !== undefined && (
                                    <span className="shrink-0 tabular-nums opacity-60">{t("tags.count", { count: suggestion.count })}</span>
                                )}
                            </>}
                        </li>
                    ))}
                </ul>
                {showEmpty && (
                    <p role="status" className="control-suggestions absolute top-full right-0 left-0 z-50 mt-1 rounded-lg px-4 py-3 text-sm shadow-lg">
                        <span className="opacity-60">{t("search.noMatches", { filter: `${listedKey}:${typed}` })}</span>
                    </p>
                )}
            </div>
        </div>
    );
};
export { type SearchQuery, ImageSearch };
