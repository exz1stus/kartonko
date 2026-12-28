/** Images that wait on this computer until the server can take them. */
export type Waiting = {
    image: Blob;
    /** Only a preview, because the original is a video. */
    ofVideo: boolean;
    name: string;
    tags: string[];
    /** The server that the board is on. */
    server: string;
    boardId?: number;
    /** How often the server failed with this image, and when to try again. */
    failures?: number;
    nextTry?: number;
};

const STORE = "waiting";
// Tells the popup about changes.
const changes = new BroadcastChannel("queue");

// Not in browser.storage, which can only hold JSON and not much of it.
function openDatabase(): Promise<IDBDatabase> {
    const request = indexedDB.open("queue", 1);
    request.onupgradeneeded = () =>
        request.result.createObjectStore(STORE, { autoIncrement: true });
    return finished(request);
}

function finished<T>(request: IDBRequest<T>): Promise<T> {
    return new Promise((resolve, reject) => {
        request.onsuccess = () => resolve(request.result);
        request.onerror = () => reject(request.error);
    });
}

async function run<T>(
    mode: IDBTransactionMode,
    action: (store: IDBObjectStore) => IDBRequest<T>,
): Promise<T> {
    const database = await openDatabase();
    try {
        const transaction = database.transaction(STORE, mode);
        const done = new Promise<void>((resolve, reject) => {
            transaction.oncomplete = () => resolve();
            transaction.onabort = () => reject(transaction.error);
        });
        const result = finished(action(transaction.objectStore(STORE)));
        // Writing can still fail after the request, when the disk is full.
        await Promise.all([result, done]);
        if (mode === "readwrite") changes.postMessage(null);
        return await result;
    } finally {
        database.close();
    }
}

export const countWaiting = () => run("readonly", (store) => store.count());

/** Returns the keys of all images, the oldest first. */
export const waitingKeys = () =>
    run("readonly", (store) => store.getAllKeys());

export const getWaiting = (key: IDBValidKey): Promise<Waiting | undefined> =>
    run("readonly", (store) => store.get(key));

export const addWaiting = (item: Waiting) =>
    run("readwrite", (store) => store.add(item));

export const updateWaiting = (key: IDBValidKey, item: Waiting) =>
    run("readwrite", (store) => store.put(item, key));

export const removeWaiting = (key: IDBValidKey) =>
    run("readwrite", (store) => store.delete(key));

export function onQueueChange(listener: () => void) {
    changes.addEventListener("message", listener);
}
