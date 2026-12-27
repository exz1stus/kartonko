import { siteOf } from "@/lib/address";
import { addToBoard, uploadImage, type UploadResult } from "@/lib/api";
import { type Clicked, downloadImage } from "@/lib/download";
import { loadSettings, type Settings } from "@/lib/settings";
import { sanitizeName } from "../../frontend/lib/sanitizeName";

const MENU_ID = "save-image";

let running = 0;

export default defineBackground(() => {
    browser.runtime.onInstalled.addListener(() => {
        browser.contextMenus.create({
            id: MENU_ID,
            title: "Save to Kartonko",
            contexts: ["image"],
        });
    });

    browser.contextMenus.onClicked.addListener(async (info, tab) => {
        if (info.menuItemId !== MENU_ID || !info.srcUrl) return;
        // Has to come first: the browser only allows it right after the click.
        // Many images can be downloaded without it, so a refusal is fine.
        await browser.permissions
            .request({ origins: ["<all_urls>"] })
            .catch(() => false);
        await save({
            srcUrl: info.srcUrl,
            linkUrl: info.linkUrl,
            tabId: tab?.id,
            frameId: info.frameId,
        });
    });

    // The ID of a notification is the page it opens, because the browser may
    // have stopped this script by the time it is clicked.
    browser.notifications.onClicked.addListener((id) => {
        if (!id.startsWith("http")) return;
        void browser.tabs.create({ url: id });
        void browser.notifications.clear(id);
    });
});

async function save(clicked: Clicked) {
    updateBadge(1);
    // Comparing with other images can take longer than the 30 seconds after which
    // the browser stops an idle script. Any call to it counts as activity.
    const keepAlive = setInterval(
        () => void browser.runtime.getPlatformInfo(),
        20_000,
    );
    try {
        const settings = await loadSettings();
        // Downloads while the user types the name.
        const downloading = downloadImage(clicked);
        downloading.catch(() => {});
        let name = settings.askName ? await askName(clicked.tabId) : "";
        if (name === null) return;
        const { image, ofVideo } = await downloading;

        for (;;) {
            const result = await uploadImage(
                settings.server,
                image,
                settings.tags,
                name,
            );
            if (result.status !== "name-taken") {
                return await report(settings, result, ofVideo);
            }
            name = await askName(
                clicked.tabId,
                `You already have an image called "${name}". Another name?`,
            );
            if (name === null) return;
        }
    } catch (error) {
        notify("Not saved", error instanceof Error ? error.message : String(error));
    } finally {
        clearInterval(keepAlive);
        updateBadge(-1);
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

async function report(
    settings: Settings,
    result: Exclude<UploadResult, { status: "name-taken" }>,
    ofVideo: boolean,
) {
    const site = siteOf(settings.server);
    if (result.status === "login") {
        return notify(
            "Not saved: you are not logged in",
            "Click to log in, then save the image again.",
            `${site}/login`,
        );
    }

    const page = `${site}/image/id/${result.id}`;
    if (result.status === "similar") {
        return notify(
            "Not saved: looks like an existing image",
            "Click to open that one. If yours is different, upload it on the site.",
            page,
        );
    }

    const title =
        result.status === "saved" ? "Saved to Kartonko" : "Already on Kartonko";
    // Images that were there already are still wanted on the board.
    const onBoard =
        settings.boardId === undefined ||
        (await addToBoard(settings.server, settings.boardId, result.id));
    if (!onBoard) {
        notify(title, "But it could not be added to the board. Choose another one in the settings.", page);
    } else if (ofVideo) {
        notify(title, "Only the preview: the original is a video.", page);
    } else if (settings.notifySaved) {
        notify(title, "Click to open it.", page);
    }
}

function notify(title: string, message: string, page?: string) {
    void browser.notifications.create(page ?? crypto.randomUUID(), {
        type: "basic",
        iconUrl: browser.runtime.getURL("/icon/128.png"),
        title,
        message,
    });
}

function updateBadge(change: number) {
    running += change;
    void browser.action.setBadgeText({ text: running ? String(running) : "" });
}
