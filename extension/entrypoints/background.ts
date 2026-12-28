import { siteOf } from "@/lib/address";
import {
    addToBoard,
    getMe,
    TryLaterError,
    uploadImage,
    type UploadResult,
} from "@/lib/api";
import { type Clicked, downloadImage } from "@/lib/download";
import {
    addWaiting,
    countWaiting,
    getWaiting,
    removeWaiting,
    updateWaiting,
    type Waiting,
    waitingKeys,
} from "@/lib/queue";
import { loadSettings, type Settings } from "@/lib/settings";
import { playSound, type Sound } from "@/lib/sound";
import { sanitizeName } from "../../frontend/lib/sanitizeName";

const MENU_ID = "save-image";
const RETRY = "retry";
/** With growing pauses, this takes some hours. */
const MAX_FAILURES = 10;

/** Images that were just clicked. Those in the queue are counted there. */
let saving = 0;
let uploadingQueue: Promise<void> | undefined;

export default defineBackground(() => {
    browser.runtime.onInstalled.addListener(() => {
        browser.contextMenus.create({
            id: MENU_ID,
            title: "Save to Kartonko",
            contexts: ["image"],
        });
        void uploadQueue();
    });
    browser.runtime.onStartup.addListener(() => void uploadQueue());
    browser.alarms.onAlarm.addListener(() => void uploadQueue());
    // The popup asks for it when it sees that the server is back.
    browser.runtime.onMessage.addListener((message) => {
        if (message === "upload-queue") void uploadQueue();
    });

    browser.contextMenus.onClicked.addListener(async (info, tab) => {
        if (info.menuItemId !== MENU_ID || !info.srcUrl) return;
        // Has to come first: the browser only allows it right after the click.
        // Many images can be downloaded without it, so a refusal is fine.
        await browser.permissions
            .request({ origins: ["<all_urls>"] })
            .catch(() => false);
        saving++;
        await working(() =>
            save({
                srcUrl: info.srcUrl!,
                linkUrl: info.linkUrl,
                tabId: tab?.id,
                frameId: info.frameId,
            }).finally(() => saving--),
        );
    });

    // The ID of a notification is the page it opens, because the browser may
    // have stopped this script by the time it is clicked.
    browser.notifications.onClicked.addListener((id) => {
        if (!id.startsWith("http")) return;
        void browser.tabs.create({ url: id });
        void browser.notifications.clear(id);
    });
});

/** Keeps the badge up to date, and reports what goes wrong. */
async function working(action: () => Promise<void>) {
    await showBadge();
    // Comparing with other images can take longer than the 30 seconds after which
    // the browser stops an idle script. Any call to it counts as activity.
    const keepAlive = setInterval(
        () => void browser.runtime.getPlatformInfo(),
        20_000,
    );
    try {
        await action();
    } catch (error) {
        sound("error");
        notify("Not saved", messageOf(error));
    } finally {
        clearInterval(keepAlive);
        await showBadge();
    }
}

async function save(clicked: Clicked) {
    const settings = await loadSettings();
    // Downloads while the user types the name.
    const downloading = downloadImage(clicked);
    downloading.catch(() => {});
    let name = settings.askName ? await askName(clicked.tabId) : "";
    if (name === null) return;
    const { server, tags, boardId } = settings;
    const item = { ...(await downloading), server, tags, boardId };

    for (;;) {
        let result: UploadResult;
        try {
            result = await uploadImage(server, item.image, tags, name);
        } catch (error) {
            if (!(error instanceof TryLaterError)) throw error;
            return await wait(settings, { ...item, name }, error.message);
        }
        if (result.status === "login") {
            return await wait(settings, { ...item, name });
        }
        if (result.status !== "name-taken") {
            await finish(settings, item, result);
            // The server works, so it can take the others too.
            void uploadQueue();
            return;
        }
        name = await askName(
            clicked.tabId,
            `You already have an image called "${name}". Another name?`,
        );
        if (name === null) return;
    }
}

/** Puts an image in the queue. Without a reason, the user has to log in. */
async function wait(settings: Settings, item: Waiting, reason?: string) {
    const { queueSize } = settings;
    const why = reason ?? "You are not logged in.";
    if ((await countWaiting()) >= queueSize) {
        sound("error");
        return queueSize > 0
            ? notify(
                  "Not saved: the queue is full",
                  `${why} The queue has no room for more than ${queueSize}. You can change that in the settings.`,
              )
            : notify("Not saved", `${why} The queue is turned off in the settings.`);
    }
    await addWaiting(item);
    await retryLater();
    if (!reason) return await askToLogIn(settings.server);
    sound("saved");
    notify(
        "Not uploaded yet",
        `${reason} The image is kept in the browser and will upload by itself.`,
    );
}

async function askToLogIn(server: string) {
    sound("error");
    await browser.storage.session.set({ askedToLogIn: true });
    const count = await countWaiting();
    notify(
        "Not uploaded yet: you are not logged in",
        `${count === 1 ? "The image is" : `${count} images are`} kept in the browser. Click to log in, the upload then starts by itself.`,
        `${siteOf(server)}/login`,
    );
}

async function retryLater() {
    // Creating it again would start the minute over.
    if (await browser.alarms.get(RETRY)) return;
    await browser.alarms.create(RETRY, { periodInMinutes: 1 });
}

/** Uploads the images that wait, unless that is going on already. */
function uploadQueue(): Promise<void> {
    uploadingQueue ??= working(uploadWaiting).finally(() => {
        uploadingQueue = undefined;
    });
    return uploadingQueue;
}

async function uploadWaiting() {
    if ((await countWaiting()) === 0) {
        await browser.alarms.clear(RETRY);
        return;
    }
    await retryLater();
    const settings = await loadSettings();
    const { server } = settings;
    let saved = 0;

    try {
        // Finds out without sending the images.
        if (!(await getMe(server))) {
            const { askedToLogIn } =
                await browser.storage.session.get("askedToLogIn");
            if (!askedToLogIn) await askToLogIn(server);
            return;
        }
        await browser.storage.session.remove("askedToLogIn");

        for (const key of await waitingKeys()) {
            const item = await getWaiting(key);
            if (!item || (item.nextTry ?? 0) > Date.now()) continue;
            if (await uploadOne(settings, key, item)) saved++;
            await showBadge();
        }
        if ((await countWaiting()) === 0) await browser.alarms.clear(RETRY);
    } catch (error) {
        // The others would fail too. The alarm tries again.
        if (!(error instanceof TryLaterError)) throw error;
    }

    if (saved === 0) return;
    sound("saved");
    if (settings.notifySaved) {
        notify(
            saved === 1 ? "Uploaded 1 image" : `Uploaded ${saved} images`,
            `${saved === 1 ? "It was" : "They were"} waiting in the browser. Click to open Kartonko.`,
            siteOf(server),
        );
    }
}

/** Uploads an image of the queue. Returns if it was saved without a problem. */
async function uploadOne(
    settings: Settings,
    key: IDBValidKey,
    item: Waiting,
): Promise<boolean> {
    const { server } = settings;
    // The server may have been corrected. Boards belong to the old one.
    if (item.server !== server) item.boardId = undefined;

    let result: UploadResult;
    try {
        result = await uploadImage(server, item.image, item.tags, item.name);
        if (result.status === "name-taken") {
            // Nobody is there to ask, and the image matters more.
            result = await uploadImage(server, item.image, item.tags, "");
        }
    } catch (error) {
        if (error instanceof TryLaterError) {
            if (error.reason !== "broken") throw error;
            // May be because of this image, so the others go on.
            const failures = (item.failures ?? 0) + 1;
            if (failures < MAX_FAILURES) {
                const minutes = Math.min(2 ** failures, 60);
                const nextTry = Date.now() + minutes * 60_000;
                await updateWaiting(key, { ...item, failures, nextTry });
                return false;
            }
        }
        await removeWaiting(key);
        sound("error");
        notify(
            "Not saved: an image from the queue",
            error instanceof TryLaterError
                ? `${error.message} It failed ${MAX_FAILURES} times with this image, so it was removed.`
                : messageOf(error),
        );
        return false;
    }
    // Stays for the next time, when the user is asked to log in.
    if (result.status === "login" || result.status === "name-taken") return false;

    await removeWaiting(key);
    return finish(settings, item, result, true);
}

/** Returns null if the user cancelled, and no name where a page cannot ask. */
async function askName(
    tabId: number | undefined,
    question = "Name of the image, can be empty:",
): Promise<string | null> {
    if (tabId === undefined || tabId < 0) return "";
    try {
        const [answer] = await browser.scripting.executeScript({
            target: { tabId },
            func: (text: string) => ({ name: window.prompt(text) }),
            args: [question],
        });
        const name = answer?.result?.name;
        return name === null ? null : sanitizeName(name ?? "");
    } catch {
        return "";
    }
}

/** Adds the image to the board and tells the user. Returns if nothing is wrong.
 * Images from the queue are only mentioned then, as there may be many. */
async function finish(
    settings: Settings,
    item: Pick<Waiting, "boardId" | "ofVideo">,
    result: Extract<UploadResult, { id: number }>,
    fromQueue = false,
): Promise<boolean> {
    const page = `${siteOf(settings.server)}/image/id/${result.id}`;
    if (result.status === "similar") {
        sound("error");
        notify(
            "Not saved: a similar image exists",
            "Click to see it. If yours is different, upload it on the website.",
            page,
        );
        return false;
    }

    const isNew = result.status === "saved";
    const title = isNew ? "Saved to Kartonko" : "Already on Kartonko";
    // Images that were there already are still wanted on the board.
    const boardProblem =
        item.boardId === undefined
            ? undefined
            : await addToBoard(settings.server, item.boardId, result.id);
    if (boardProblem) {
        sound("error");
        notify(`${title}, but not on your board`, boardProblem, page);
        return false;
    }
    if (item.ofVideo) {
        sound("saved");
        notify(
            title,
            "Only the preview image, because the original is a video. Click to open it.",
            page,
        );
        return false;
    }
    if (fromQueue) return true;

    sound("saved");
    if (settings.notifySaved) {
        const board = item.boardId === undefined ? "" : "It is on your board. ";
        const same = isNew ? "" : "The same image was uploaded before. ";
        notify(title, `${same}${board}Click to open it.`, page);
    }
    return true;
}

/** Does not wait for it, so that a sound never delays a save. */
function sound(name: Sound) {
    void loadSettings().then(({ sounds }) => {
        if (sounds) void playSound(name);
    });
}

function messageOf(error: unknown): string {
    return error instanceof Error ? error.message : String(error);
}

function notify(title: string, message: string, page?: string) {
    void browser.notifications.create(page ?? crypto.randomUUID(), {
        type: "basic",
        iconUrl: browser.runtime.getURL("/icon/128.png"),
        title,
        message,
        silent: true,
    });
}

/** Counts the images that are not on the server yet. */
async function showBadge() {
    const count = saving + (await countWaiting());
    await browser.action.setBadgeText({ text: count ? String(count) : "" });
}
