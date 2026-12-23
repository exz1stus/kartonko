"use client";
import React, { useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from "react";
import { useDebounce, useDebouncedCallback } from "use-debounce";
import { Search, X } from "lucide-react";
import { useTranslations } from "@/contexts/LocaleContext";
import { getTags } from "@/lib/api/generated/client";
import { SearchQuery } from "@/lib/query";
import { sanitizeName } from "@/lib/sanitizeName";
import {
    activeToken,
    addFilter,
    Draft,
    extractFilters,
    Filter,
    FilterKey,
    formatFilter,
    fromQuery,
    insertKey,
    removeActiveToken,
    suggestKeys,
    toQuery,
} from "@/lib/searchLanguage";
import { cn } from "@/lib/utils";

interface Props {
    initialQuery?: SearchQuery;
    onQueryChange: (query: SearchQuery) => void;
    className?: string;
}

type Suggestion = { type: "key"; key: FilterKey } | { type: "tag"; tag: string };

const TAG_SUGGESTIONS = 8;
const emptyDraft: Draft = { value: "", caret: 0 };

const ImageSearch: React.FC<Props> = ({ initialQuery = {}, onQueryChange, className }) => {
    const { t } = useTranslations();
    const listId = useId();
    const inputRef = useRef<HTMLInputElement>(null);
    const [initial] = useState(() => fromQuery(initialQuery));
    const [filters, setFilters] = useState<Filter[]>(initial.filters);
    const [draft, setDraft] = useState<Draft>(initial.draft);
    const [open, setOpen] = useState(false);
    // Index picked with the arrow keys; null leaves the default choice.
    const [picked, setPicked] = useState<number | null>(null);
    const [tagHints, setTagHints] = useState<string[]>([]);

    const userId = initialQuery.user_id;
    const queryKey = useMemo(() => {
        const query = toQuery(filters, draft);
        // An explicit user: filter wins over the page's own user.
        return JSON.stringify(userId && !query.username ? { ...query, user_id: userId } : query);
    }, [filters, draft, userId]);
    const sentKey = useRef(queryKey);
    const sendQuery = useDebouncedCallback((key: string) => {
        if (key === sentKey.current) return;
        sentKey.current = key;
        onQueryChange(JSON.parse(key) as SearchQuery);
    }, 200);
    useEffect(() => sendQuery(queryKey), [queryKey, sendQuery]);

    const active = activeToken(draft);
    const tagPrefix = active?.key === "tag" ? sanitizeName(active.raw.replaceAll('"', "").trim()) : null;
    const [debouncedTagPrefix] = useDebounce(tagPrefix, 150);
    useEffect(() => {
        if (debouncedTagPrefix === null || !open) return;
        let cancelled = false;
        getTags({ prefix: debouncedTagPrefix, limit: TAG_SUGGESTIONS })
            .then((tags) => { if (!cancelled) setTagHints(tags.map((tag) => tag.name)); })
            .catch((error) => console.error("Could not load tag suggestions:", error));
        return () => { cancelled = true; };
    }, [debouncedTagPrefix, open]);

    const usedTags = new Set(filters.filter((filter) => filter.key === "tag").map((filter) => filter.value));
    const suggestions: Suggestion[] = tagPrefix !== null
        ? tagHints
            .filter((tag) => tag.toLowerCase().startsWith(tagPrefix) && !usedTags.has(tag))
            .sort((a, b) => Number(b === tagPrefix) - Number(a === tagPrefix))
            .map((tag) => ({ type: "tag", tag }))
        : active ? [] : suggestKeys(draft).map((key) => ({ type: "key", key }));
    const showList = open && suggestions.length > 0;
    // Enter must still finish plain text, so only tags have a default choice.
    const highlighted = !showList ? -1
        : picked !== null && picked < suggestions.length ? picked
        : tagPrefix ? 0 : -1;

    // React moves the caret to the end when the value is set from code.
    useLayoutEffect(() => {
        const input = inputRef.current;
        if (input && document.activeElement === input && input.selectionStart === input.selectionEnd && input.selectionStart !== draft.caret)
            input.setSelectionRange(draft.caret, draft.caret);
    }, [draft]);

    const update = (next: Draft, all = false) => {
        const extracted = extractFilters(next, all);
        if (extracted.filters.length) setFilters((current) => extracted.filters.reduce(addFilter, current));
        setDraft(extracted.draft);
        setPicked(null);
    };

    const accept = (suggestion: Suggestion) => {
        if (suggestion.type === "key") {
            setDraft(insertKey(draft, suggestion.key));
        } else {
            setFilters((current) => addFilter(current, { key: "tag", value: suggestion.tag }));
            setDraft(removeActiveToken(draft));
        }
        setPicked(null);
        setOpen(suggestion.type === "key");
        inputRef.current?.focus();
    };

    const removeFilter = (filter: Filter) => {
        setFilters((current) => current.filter((item) => item !== filter));
        inputRef.current?.focus();
    };

    const clear = () => {
        setFilters([]);
        setDraft(emptyDraft);
        setPicked(null);
        inputRef.current?.focus();
    };

    const onChange = (event: React.ChangeEvent<HTMLInputElement>) => {
        const { value, selectionStart } = event.target;
        const pasted = (event.nativeEvent as InputEvent).inputType === "insertFromPaste";
        setOpen(true);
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
                } else if (active && active.raw.replaceAll('"', "").trim()) {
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
                if (showList) setOpen(false);
                else setDraft(emptyDraft);
                return;
            case "Backspace": {
                const last = filters.at(-1);
                if (!last || selectionStart !== 0 || selectionEnd !== 0) return;
                event.preventDefault();
                setFilters(filters.slice(0, -1));
                if (event.ctrlKey || event.metaKey) return;
                const text = formatFilter(last);
                setDraft({ value: draft.value ? `${text} ${draft.value}` : text, caret: text.length });
                setOpen(true);
                return;
            }
        }
    };

    const isEmpty = filters.length === 0 && draft.value === "";

    return (
        <div className={cn("interface-opacity-group", className)}>
            <div className="relative" role="search">
                <div
                    className="control-shell flex min-h-11 cursor-text items-center gap-2 px-3"
                    onMouseDown={(event) => {
                        if (event.target instanceof Element && event.target.closest("input, button")) return;
                        event.preventDefault();
                        inputRef.current?.focus();
                    }}
                >
                    <Search aria-hidden="true" size={18} className="shrink-0 text-[var(--control-placeholder)]" />
                    <div className="flex min-w-0 flex-1 flex-wrap items-center gap-1.5 py-1.5">
                        {filters.map((filter) => (
                            <span key={`${filter.key}:${filter.value}`} className="control-tag inline-flex max-w-full items-center rounded-full py-0.5 pr-1 pl-2.5 text-sm">
                                <span className="shrink-0 opacity-60">{filter.key}:</span>
                                <span className="truncate" title={filter.value}>{filter.value}</span>
                                <button
                                    type="button"
                                    onClick={() => removeFilter(filter)}
                                    aria-label={t("search.removeFilter", { filter: formatFilter(filter) })}
                                    className="ml-1 flex size-5 shrink-0 items-center justify-center control-clear rounded-full text-[var(--control-placeholder)] transition-colors"
                                >
                                    <X aria-hidden="true" size={13} />
                                </button>
                            </span>
                        ))}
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
                            placeholder={filters.length ? "" : t("search.images")}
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
                            key={suggestion.type === "key" ? suggestion.key : suggestion.tag}
                            id={`${listId}-${index}`}
                            role="option"
                            aria-selected={index === highlighted}
                            // Keeps focus in the input.
                            onMouseDown={(event) => { event.preventDefault(); accept(suggestion); }}
                            className={cn(
                                "flex cursor-pointer items-baseline gap-3 px-4 py-2 transition-colors",
                                index === highlighted && "bg-[color-mix(in_srgb,var(--control-foreground)_12%,transparent)]",
                            )}
                        >
                            {suggestion.type === "key" ? <>
                                <span className="w-20 shrink-0 font-medium">{suggestion.key}:</span>
                                <span className="min-w-0 truncate opacity-60">{t(`search.filter.${suggestion.key}`)}</span>
                            </> : <span className="truncate">{suggestion.tag}</span>}
                        </li>
                    ))}
                </ul>
            </div>
        </div>
    );
};
export { type SearchQuery, ImageSearch };
