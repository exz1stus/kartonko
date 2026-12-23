/** Scope of the gallery selection on the discover page. */
export const DISCOVER_SCOPE = "discover";

// The gallery selects by number, but items have IDs of any form. These numbers
// are not image IDs and must never be sent to the server.
const numbers = new Map<string, number>();

export function selectionId(sourceId: number, itemId: string): number {
    const key = `${sourceId}/${itemId}`;
    let number = numbers.get(key);
    if (number === undefined) {
        number = numbers.size + 1;
        numbers.set(key, number);
    }
    return number;
}
