import type en from "../messages/en.json";

/** What the keys and the mouse would act on now. */
export interface KeyContext {
    area: "gallery" | "picker" | "discover" | "queue" | null;
    /** What is under the pointer. */
    over: "image" | "tag" | "drop" | null;
    typing: "search" | "tags" | "text" | null;
    dragging: "files" | "images" | null;
    dialog: boolean;
    hasSearch: boolean;
    selected: number;
    canDelete: boolean;
    shift: boolean;
    command: boolean;
}

/** Modifiers and mouse actions have names, other keys are shown as they are. */
type MouseAction = "left" | "right" | "drag";
export type HintKey = "shift" | "command" | MouseAction | (string & {});
export const isMouse = (key: HintKey): key is MouseAction => key === "left" || key === "right" || key === "drag";
type Label = keyof typeof en extends infer Key ? Key extends `keys.${infer Name}` ? Name : never : never;

export interface KeyHint {
    keys: HintKey[];
    /** A message under `keys.`. */
    label: Label;
}

const hint = (label: Label, ...keys: HintKey[]): KeyHint => ({ keys, label });

/**
 * The hints of the footer, most useful first, as the end may not fit.
 *
 * The rules behind the keys: Shift reaches further (a range, or an upload right
 * away), Ctrl or Cmd picks single things, Esc goes back, Delete removes.
 * While a modifier is held, only what it changes is shown.
 */
export function hintsFor(context: KeyContext): KeyHint[] {
    const { area, over, typing, dragging, shift, command, selected } = context;
    if (dragging === "images") return [hint("dropOnBoard", "drag")];
    if (dragging === "files") {
        if (over !== "drop") return [];
        return shift ? [hint("uploadNow", "shift", "drag")] : [hint("addToUpload", "drag"), hint("uploadNow", "shift", "drag")];
    }
    if (over === "tag") return [hint("removeTag", "command", "left")];
    if (typing === "search") return [hint("choose", "↑", "↓"), hint("complete", "Tab"), hint("search", "Enter"), hint("back", "Esc")];
    if (typing === "tags") return [hint("choose", "↑", "↓"), hint("addTag", "Enter"), hint("removeLast", "command", "⌫"), hint("clearText", "Esc")];
    if (typing) return [];
    if (context.dialog) return [hint("close", "Esc")];
    if (!area) return [];

    const image = over === "image";
    const grid = area !== "queue";
    const uploads = area === "discover" && image;
    if (shift) return [
        ...(uploads ? [hint("uploadNow", "shift", "right")] : []),
        ...(image ? [hint("range", "shift", "left")] : []),
        ...(grid ? [hint("addArea", "shift", "drag")] : []),
    ];
    if (command) return [
        ...(image ? [hint("pick", "command", "left")] : []),
        ...(grid ? [hint("invertArea", "command", "drag")] : []),
        hint("selectAll", "command", "A"),
        ...(selected ? [hint("clear", "command", "D")] : []),
    ];
    return [
        ...(image ? [hint("show", "left")] : []),
        ...(image && (area === "gallery" || area === "picker") ? [hint("openPage", "right")] : []),
        ...(uploads ? [hint("addToUpload", "right"), hint("uploadNow", "shift", "right")] : []),
        ...(selected ? [hint("clear", "Esc")] : []),
        ...(selected && context.canDelete ? [hint(area === "queue" ? "remove" : "delete", "Del")] : []),
        ...(image && (area === "gallery" || area === "picker") ? [hint("toBoard", "drag")] : []),
        ...(!image && grid ? [hint("area", "drag")] : []),
        ...(image ? [hint("range", "shift", "left"), hint("pick", "command", "left")] : []),
        hint("selectAll", "command", "A"),
        ...(context.hasSearch ? [hint("search", "/")] : []),
    ];
}
