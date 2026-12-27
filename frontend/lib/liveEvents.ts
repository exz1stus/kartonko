/** The browser only connects again by itself if the server answered. */
const RETRY_MS = 5000;

/**
 * Listens to events of the server while the tab is visible, because a browser
 * has only a few connections for all tabs. `listen` gets every new connection.
 * Returns a function to stop.
 */
export function liveEvents(url: string, listen: (events: EventSource) => void): () => void {
    let events: EventSource | null = null;
    let retry: ReturnType<typeof setTimeout> | undefined;
    const connect = () => {
        clearTimeout(retry);
        events?.close();
        events = null;
        if (document.hidden) return;
        const connection = events = new EventSource(url);
        listen(connection);
        connection.addEventListener("error", () => {
            if (connection === events && connection.readyState === EventSource.CLOSED) retry = setTimeout(connect, RETRY_MS);
        });
    };
    connect();
    document.addEventListener("visibilitychange", connect);
    return () => {
        document.removeEventListener("visibilitychange", connect);
        clearTimeout(retry);
        events?.close();
    };
}
