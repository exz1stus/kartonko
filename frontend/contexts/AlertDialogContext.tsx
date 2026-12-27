"use client";

import * as React from "react";
import {
    AlertDialog,
    AlertDialogAction,
    AlertDialogCancel,
    AlertDialogContent,
    AlertDialogDescription,
    AlertDialogFooter,
    AlertDialogHeader,
    AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { useTranslations } from "@/contexts/LocaleContext";

type DialogOptions = {
    title?: string;
    confirmText?: string;
    cancelText?: string;
    /** Shown below the message. */
    content?: React.ReactNode;
};

export interface Choice {
    value: string;
    label: string;
    /** It cannot be undone. */
    danger?: boolean;
}

type ChoiceOptions = Omit<DialogOptions, "confirmText"> & { choices: Choice[] };

type DialogContextType = {
    openDialog: (message: string, options?: DialogOptions) => Promise<boolean>;
    openChoice: (message: string, options: ChoiceOptions) => Promise<string | null>;
};

const DialogContext = React.createContext<DialogContextType | undefined>(
    undefined,
);

export const AlertDialogProvider: React.FC<{ children: React.ReactNode }> = ({
    children,
}) => {
    const { t } = useTranslations();
    const [state, setState] = React.useState<{
        open: boolean;
        message: string;
        options: ChoiceOptions;
        resolve?: (value: string | null) => void;
    }>({ open: false, message: "", options: { choices: [] } });

    const openChoice = (message: string, options: ChoiceOptions) => {
        return new Promise<string | null>((resolve) => {
            setState({ open: true, message, options, resolve });
        });
    };

    const openDialog = async (message: string, { confirmText, ...options }: DialogOptions = {}) =>
        await openChoice(message, { ...options, choices: [{ value: "ok", label: confirmText || t("confirm.ok") }] }) !== null;

    const handleClose = (result: string | null) => {
        if (state.resolve) state.resolve(result);
        setState({ ...state, open: false, resolve: undefined });
    };

    const { choices, content, title, cancelText } = state.options;
    // Several long buttons do not fit next to each other.
    const stacked = choices.length > 1;
    return (
        <DialogContext.Provider value={{ openDialog, openChoice }}>
            {children}
            <AlertDialog
                open={state.open}
                onOpenChange={() => handleClose(null)}
            >
                <AlertDialogContent className={content ? "sm:max-w-2xl" : undefined}>
                    <AlertDialogHeader>
                        <AlertDialogTitle>
                            {title || t("confirm.title")}
                        </AlertDialogTitle>
                        <AlertDialogDescription>
                            {state.message}
                        </AlertDialogDescription>
                    </AlertDialogHeader>
                    {content}
                    <AlertDialogFooter className={stacked ? "flex flex-col-reverse sm:flex-col-reverse gap-2" : "flex gap-2"}>
                        <AlertDialogCancel onClick={() => handleClose(null)}>
                            {cancelText || t("confirm.cancel")}
                        </AlertDialogCancel>
                        {choices.toReversed().map(({ value, label, danger }) => (
                            <AlertDialogAction key={value} variant={danger ? "destructive" : stacked ? "outline" : "default"} onClick={() => handleClose(value)}>
                                <span className="truncate">{label}</span>
                            </AlertDialogAction>
                        ))}
                    </AlertDialogFooter>
                </AlertDialogContent>
            </AlertDialog>
        </DialogContext.Provider>
    );
};

const useDialogContext = () => {
    const context = React.useContext(DialogContext);
    if (!context)
        throw new Error("useDialog must be used within an AlertDialogProvider");
    return context;
};

/** Asks a question with a yes and a no. */
export const useDialog = () => useDialogContext().openDialog;

/** Asks which of several things to do. Resolves to null for none of them. */
export const useChoice = () => useDialogContext().openChoice;
