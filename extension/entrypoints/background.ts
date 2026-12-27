import { siteOf } from "@/lib/address";
import {
    addToBoard,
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
    type Waiting,
    waitingKeys,
} from "@/lib/queue";
import { loadSettings, type Settings } from "@/lib/settings";
import { playSound, type Sound } from "@/lib/sound";
import { sanitizeName } from "../../frontend/lib/sanitizeName";

const MENU_ID = "save-image";
const RETRY = "retry";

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

async function wait(settings: Settings, item: Waiting, reason: string) {
    if ((await countWaiting()) >= settings.queueSize) {
        sound("error");
        return notify(
            "Not saved",
            settings.queueSize > 0 ? `${reason} The queue is full.` : reason,
        );
    }
    await addWaiting(item);
    await retryLater();
    sound("saved");
    notify("Waiting to be saved", `${reason} The image is uploaded later.`);
}

function retryLater() {
    return browser.alarms.create(RETRY, { periodInMinutes: 1 });
}

/** Uploads the images that wait, unless that is going on already. */
function uploadQueue(): Promise<void> {
    uploadingQueue ??= working(uploadWaiting).finally(() => {
        uploadingQueue = undefined;
    });
    return uploadingQueue;
}

async function uploadWaiting() {
    const settings = await loadSettings();
    const { server } = settings;
    let saved = 0;

    for (const key of await waitingKeys()) {
        const item = await getWaiting(key);
        if (!item) continue;
        // The server may have been corrected. Boards belong to the old one.
        if (item.server !== server) item.boardId = undefined;

        try {
            let result = await uploadImage(server, item.image, item.tags, item.name);
            if (result.status === "name-taken") {
                // Nobody is there to ask, and the image matters more.
                result = await uploadImage(server, item.image, item.tags, "");
            }
            if (result.status === "login") {
                // Goes on when the popup is opened or something else is saved.
                await browser.alarms.clear(RETRY);
                sound("error");
                notify(
                    "Images wait for you to log in",
                    "Click to log in, then open the extension.",
                    `${siteOf(server)}/login`,
                );
                break;
            }
            if (result.status !== "name-taken") {
                if (await finish(settings, item, result, true)) saved++;
            }
        } catch (error) {
            if (error instanceof TryLaterError) {
                await retryLater();
                break;
            }
            sound("error");
            notify("Not saved", messageOf(error));
        }
        await removeWaiting(key);
        await showBadge();
    }

    if ((await countWaiting()) === 0) await browser.alarms.clear(RETRY);
    if (saved === 0) return;
    sound("saved");
    if (settings.notifySaved) {
        notify(
            saved === 1 ? "Saved a waiting image" : `Saved ${saved} waiting images`,
            "Click to open Kartonko.",
            siteOf(server),
        );
    }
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
    result: Exclude<UploadResult, { status: "name-taken" }>,
    fromQueue = false,
): Promise<boolean> {
    const site = siteOf(settings.server);
    if (result.status === "login") {
        sound("error");
        notify(
            "Not saved: you are not logged in",
            "Click to log in, then save the image again.",
            `${site}/login`,
        );
        return false;
    }

    const page = `${site}/image/id/${result.id}`;
    if (result.status === "similar") {
        sound("error");
        notify(
            "Not saved: looks like an existing image",
            "Click to open that one. If yours is different, upload it on the site.",
            page,
        );
        return false;
    }

    const title =
        result.status === "saved" ? "Saved to Kartonko" : "Already on Kartonko";
    // Images that were there already are still wanted on the board.
    const onBoard =
        item.boardId === undefined ||
        (await addToBoard(settings.server, item.boardId, result.id));
    if (!onBoard) {
        sound("error");
        notify(title, "But it could not be added to the board.", page);
    } else if (item.ofVideo) {
        sound("saved");
        notify(title, "Only the preview: the original is a video.", page);
    } else {
        if (fromQueue) return true;
        sound("saved");
        if (settings.notifySaved) notify(title, "Click to open it.", page);
        return true;
    }
    return false;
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
