export interface SelectionGesture<T> {
    order: T[];
    start: T;
    base: T[];
    mode: "select" | "deselect";
}

export function selectionRange<T>(order: T[], start: T, end: T): T[] {
    const startIndex = order.indexOf(start);
    const endIndex = order.indexOf(end);
    if (startIndex < 0 || endIndex < 0) return [end];
    const first = Math.min(startIndex, endIndex);
    const last = Math.max(startIndex, endIndex);
    return order.slice(first, last + 1);
}

export function beginSelection<T>(args: {
    order: T[];
    target: T;
    selected: T[];
    anchor: T | null;
    shift: boolean;
    additive: boolean;
}): { selected: T[]; anchor: T; gesture: SelectionGesture<T> } {
    const { order, target, selected, anchor, shift, additive } = args;

    if (shift) {
        const start = anchor !== null && order.includes(anchor) ? anchor : target;
        const base = additive ? selected : [];
        const range = selectionRange(order, start, target);
        return {
            selected: [...new Set([...base, ...range])],
            anchor: start,
            gesture: { order, start, base, mode: "select" },
        };
    }

    const alreadySelected = selected.includes(target);
    if (additive) {
        const mode = alreadySelected ? "deselect" : "select";
        const base = alreadySelected ? selected.filter((id) => id !== target) : selected;
        return {
            selected: alreadySelected ? base : [...base, target],
            anchor: target,
            gesture: { order, start: target, base, mode },
        };
    }

    return {
        selected: [target],
        anchor: target,
        gesture: { order, start: target, base: [], mode: "select" },
    };
}

export function extendSelection<T>(gesture: SelectionGesture<T>, target: T): T[] {
    const range = selectionRange(gesture.order, gesture.start, target);
    return gesture.mode === "select"
        ? [...new Set([...gesture.base, ...range])]
        : gesture.base.filter((id) => !range.includes(id));
}

/** What a selection becomes when a rectangle covers these items. */
export function sweepSelection<T>(base: T[], swept: T[], mode: "replace" | "add" | "invert"): T[] {
    if (mode === "replace") return swept;
    const before = new Set(base);
    const added = swept.filter((id) => !before.has(id));
    if (mode === "add") return [...base, ...added];
    const covered = new Set(swept);
    return [...base.filter((id) => !covered.has(id)), ...added];
}
