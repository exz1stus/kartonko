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

type DialogContextType = {
    openDialog: (message: string, options?: DialogOptions) => Promise<boolean>;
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
        options: DialogOptions;
        resolve?: (value: boolean) => void;
    }>({ open: false, message: "", options: {} });

    const openDialog = (message: string, options: DialogOptions = {}) => {
        return new Promise<boolean>((resolve) => {
            setState({ open: true, message, options, resolve });
        });
    };

    const handleClose = (result: boolean) => {
        if (state.resolve) state.resolve(result);
        setState({ ...state, open: false, resolve: undefined });
    };

    return (
        <DialogContext.Provider value={{ openDialog }}>
            {children}
            <AlertDialog
                open={state.open}
                onOpenChange={() => handleClose(false)}
            >
                <AlertDialogContent className={state.options.content ? "sm:max-w-2xl" : undefined}>
                    <AlertDialogHeader>
                        <AlertDialogTitle>
                            {state.options.title || t("confirm.title")}
                        </AlertDialogTitle>
                        <AlertDialogDescription>
                            {state.message}
                        </AlertDialogDescription>
                    </AlertDialogHeader>
                    {state.options.content}
                    <AlertDialogFooter className="flex gap-2">
                        <AlertDialogCancel onClick={() => handleClose(false)}>
                            {state.options.cancelText || t("confirm.cancel")}
                        </AlertDialogCancel>
                        <AlertDialogAction onClick={() => handleClose(true)}>
                            {state.options.confirmText || t("confirm.ok")}
                        </AlertDialogAction>
                    </AlertDialogFooter>
                </AlertDialogContent>
            </AlertDialog>
        </DialogContext.Provider>
    );
};

export const useDialog = () => {
    const context = React.useContext(DialogContext);
    if (!context)
        throw new Error("useDialog must be used within an AlertDialogProvider");
    return context.openDialog;
};
