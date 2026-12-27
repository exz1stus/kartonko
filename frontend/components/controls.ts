/** Classes that the discover page and the galleries share. */
const focus = "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring";
const button = `inline-flex shrink-0 items-center justify-center gap-2 rounded-lg px-3 h-9 text-sm font-medium whitespace-nowrap transition-colors cursor-pointer disabled:cursor-default disabled:opacity-50! ${focus}`;

export const primaryButton = `${button} bg-primary-0 text-primary-foreground not-disabled:hover:bg-primary-20`;
export const secondaryButton = `${button} border border-surface-30 hover:bg-surface-20`;
export const dangerButton = `${button} border border-surface-30 text-red-500 hover:bg-surface-20`;
export const iconButton = `inline-flex shrink-0 items-center justify-center rounded-lg size-8 text-muted-foreground transition-colors hover:bg-surface-20 hover:text-foreground cursor-pointer ${focus}`;

/** A list in one frame, with lines between the rows. */
export const list = "divide-y divide-surface-20 overflow-hidden rounded-xl border border-surface-20";
export const row = "flex w-full items-center gap-3 px-3 py-2 text-left";
export const rowButton = `${row} transition-colors enabled:cursor-pointer enabled:hover:bg-surface-20 disabled:opacity-60 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring`;

/** The top of a page with a gallery, for chips and what belongs to all of it. */
export const bar = "flex items-center gap-2 px-4 border-surface-20 border-b h-14 shrink-0";
export const chip = (active: boolean) =>
    `inline-flex h-9 shrink-0 items-center gap-2 rounded-lg border px-3 text-sm transition-colors cursor-pointer focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring ${active ? "gallery-selection-toggle-selected" : "border-transparent hover:bg-surface-20"}`;
