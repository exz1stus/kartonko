export type Settings = {
    /** Address of the API. */
    server: string;
    /** Board that new images are added to, on that server. */
    boardId?: number;
    tags: string[];
    askName: boolean;
    /** Problems are always shown. */
    notifySaved: boolean;
    sounds: boolean;
    /** How many images may wait for the server. */
    queueSize: number;
};

export const DEFAULT_SERVER = "https://api.kartonko.lol";

export const defaultSettings: Settings = {
    server: DEFAULT_SERVER,
    tags: [],
    askName: false,
    notifySaved: true,
    sounds: true,
    queueSize: 50,
};

export async function loadSettings(): Promise<Settings> {
    return { ...defaultSettings, ...(await browser.storage.local.get(null)) };
}

export async function saveSettings(settings: Settings): Promise<void> {
    // Missing values would stay as they were.
    if (settings.boardId === undefined) await browser.storage.local.remove("boardId");
    await browser.storage.local.set(settings);
}
