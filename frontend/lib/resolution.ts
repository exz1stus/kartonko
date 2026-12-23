// Values of the resolution: filter. The backend decides what they mean, in
// backend/internal/image/resolution.go.

/** Suggested names and how many pixels the shorter side has at least. */
const names: [value: string, label: string, lines: number][] = [
    ["hd", "HD", 720],
    ["fhd", "Full HD", 1080],
    ["2k", "2K, QHD", 1440],
    ["4k", "4K, UHD", 2160],
    ["8k", "8K", 4320],
];

const lookalikes: Record<string, string> = { "×": "x", "*": "x", х: "x", "≥": ">=", "≤": "<=", к: "k", р: "p" };

export const normalizeResolution = (value: string) =>
    value.toLowerCase().replace(/[\s_-]/g, "").replace(/[×*х≥≤кр]/g, (char) => lookalikes[char]);

/** Names that match what was typed, keeping a comparison like `<` before it. */
export function suggestResolutions(typed: string): { value: string; label: string }[] {
    const [, comparison, size] = /^([<>]?=?)(.*)$/.exec(typed)!;
    const matching = names.filter(([value, label, lines]) =>
        `${lines}p`.startsWith(size) || [value, ...normalizeResolution(label).split(",")].some((name) => name.startsWith(size)));
    // Numbers are finished as typed: `1080p`, `1920x1080`, `2mp`.
    const own = /^(\d{3,5}[pi]?|\d+x\d*|x\d+|\d+(\.\d+)?mp)$/.test(size) ? [{ value: typed, label: typed }] : [];
    return [...own, ...matching.map(([value, label, lines]) => ({
        value: comparison + value,
        label: `${comparison}${label} (${lines}p)`,
    }))];
}
