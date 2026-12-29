"use client";

import { useEffect, useRef } from "react";
import { getStreamImageChangesUrl } from "@/lib/api/generated/client";
import { imagesUploadedEvent } from "@/lib/image/uploadedImages";
import { liveEvents } from "@/lib/liveEvents";

/** Many images are often uploaded together. */
const WAIT_MS = 500;

/** Calls onChange after somebody added, changed or deleted images. */
export default function useImageChanges(onChange: () => void, enabled: boolean) {
    const latest = useRef(onChange);
    useEffect(() => { latest.current = onChange; });

    useEffect(() => {
        if (!enabled) return;
        let timer: ReturnType<typeof setTimeout> | undefined;
        const changed = () => {
            // Not everybody asks the server in the same moment.
            timer ??= setTimeout(() => {
                timer = undefined;
                latest.current();
            }, WAIT_MS * (1 + Math.random()));
        };
        const uploaded = () => {
            clearTimeout(timer);
            timer = undefined;
            latest.current();
        };
        window.addEventListener(imagesUploadedEvent, uploaded);
        let connected = false;
        const stop = liveEvents(`/api${getStreamImageChangesUrl()}`, (events) => {
            events.addEventListener("change", changed);
            events.addEventListener("open", () => {
                // Changes during a break were missed.
                if (connected) changed();
                connected = true;
            });
        });
        return () => {
            stop();
            window.removeEventListener(imagesUploadedEvent, uploaded);
            clearTimeout(timer);
        };
    }, [enabled]);
}
