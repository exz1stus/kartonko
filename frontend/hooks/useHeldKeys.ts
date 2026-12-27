"use client";

import { create } from "zustand";
import { isCommand } from "@/lib/keys";

/** Whether Shift and Ctrl or Cmd are held now, also while typing. */
const useHeldKeys = create(() => ({ shift: false, command: false }));

if (typeof window !== "undefined") {
    const set = (shift: boolean, command: boolean) => {
        const held = useHeldKeys.getState();
        if (held.shift !== shift || held.command !== command) useHeldKeys.setState({ shift, command });
    };
    const read = (event: KeyboardEvent | MouseEvent) => set(event.shiftKey, isCommand(event));
    const options = { capture: true, passive: true };
    window.addEventListener("keydown", read, options);
    window.addEventListener("keyup", read, options);
    // A key may change while another window has the focus, or during a drag.
    window.addEventListener("pointermove", read, options);
    window.addEventListener("dragover", read, options);
    window.addEventListener("blur", () => set(false, false));
}

export default useHeldKeys;
