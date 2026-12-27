/** Ctrl, or Cmd on a Mac. The same everywhere, so nothing should test only one. */
export const isCommand = (event: { ctrlKey: boolean; metaKey: boolean }) => event.ctrlKey || event.metaKey;

/** Keys belong to the field that has the focus. */
export const isTyping = (target: EventTarget | null) =>
    target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement || (target instanceof HTMLElement && target.isContentEditable);

/** The page behind a dialog or a menu gets no keys. */
export const hasDialog = () => document.querySelector("dialog[open], [role=dialog], [role=alertdialog], [role=menu]") !== null;
