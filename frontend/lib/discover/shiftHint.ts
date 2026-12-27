/**
 * Marks an element while Shift is held, for the styles that show what
 * Shift+right-click uploads. Used as a ref, so that nothing is drawn again.
 */
export function markShift(element: HTMLElement | null) {
    if (!element) return;
    const set = (on: boolean) => { element.toggleAttribute("data-upload-hint", on); };
    const isTyping = () => !!document.activeElement?.matches("input, textarea, [contenteditable=true]");
    const listeners = new AbortController();
    const { signal } = listeners;
    window.addEventListener("keydown", (event) => { if (event.key === "Shift" && !isTyping()) set(true); }, { signal });
    window.addEventListener("keyup", (event) => { if (event.key === "Shift") set(false); }, { signal });
    window.addEventListener("blur", () => set(false), { signal });
    // The key may have been pressed or released while another window had the focus.
    element.addEventListener("pointermove", (event) => set(event.shiftKey && event.pointerType === "mouse"), { signal });
    return () => {
        listeners.abort();
        set(false);
    };
}
