import useHeldKeys from "@/hooks/useHeldKeys";
import { isTyping } from "@/lib/keys";

/**
 * Marks an element while Shift is held, for the styles that show what
 * Shift+right-click uploads. Used as a ref, so that nothing is drawn again.
 */
export function markShift(element: HTMLElement | null) {
    if (!element) return;
    return useHeldKeys.subscribe(({ shift }) => {
        element.toggleAttribute("data-upload-hint", shift && !isTyping(document.activeElement));
    });
}
