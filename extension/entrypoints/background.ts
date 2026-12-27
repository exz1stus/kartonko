import { SITE, uploadImage } from "@/lib/api";
import { downloadImage } from "@/lib/download";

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
        await save(info.srcUrl, tab?.id, info.frameId);
    });

    browser.action.onClicked.addListener(() => {
        void browser.tabs.create({ url: SITE });
    });

    // The ID of a notification is the page it opens, because the browser may
    // have stopped this script by the time it is clicked.
    browser.notifications.onClicked.addListener((id) => {
        if (!id.startsWith(SITE)) return;
        void browser.tabs.create({ url: id });
        void browser.notifications.clear(id);
    });
});

async function save(srcUrl: string, tabId?: number, frameId?: number) {
    updateBadge(1);
    // Comparing with other images can take longer than the 30 seconds after which
    // the browser stops an idle script. Any call to it counts as activity.
    const keepAlive = setInterval(
        () => void browser.runtime.getPlatformInfo(),
        20_000,
    );
    try {
        const image = await downloadImage(srcUrl, tabId, frameId);
        const result = await uploadImage(image);
        switch (result.status) {
            case "saved":
                return notify("Saved to Kartonko", "Click to open it.", imagePage(result.id));
            case "exists":
                return notify("Already on Kartonko", "Click to open it.", imagePage(result.id));
            case "similar":
                return notify(
                    "Not saved: looks like an existing image",
                    "Click to open that one. If yours is different, upload it on the site.",
                    imagePage(result.id),
                );
            case "login":
                return notify(
                    "Not saved: you are not logged in",
                    "Click to log in, then save the image again.",
                    `${SITE}/login`,
                );
        }
    } catch (error) {
        notify("Not saved", error instanceof Error ? error.message : String(error));
    } finally {
        clearInterval(keepAlive);
        updateBadge(-1);
    }
}

function imagePage(id: number): string {
    return `${SITE}/image/id/${id}`;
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
