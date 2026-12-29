let running: Promise<unknown> = Promise.resolve();

/** Remembers a check of files that are in the upload queue already. */
export function trackUploadCheck(check: Promise<unknown>) {
    running = Promise.allSettled([running, check]);
}

/** Waits until the queue has no files that may still be taken off it. */
export const uploadChecksDone = () => running;
