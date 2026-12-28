import { parseServer, siteOf } from "@/lib/address";
import { type Board, getBoards, getMe, TryLaterError } from "@/lib/api";
import { countWaiting, onQueueChange } from "@/lib/queue";
import {
    defaultSettings,
    loadSettings,
    saveSettings,
    type Settings,
} from "@/lib/settings";
import { sanitizeName } from "../../../frontend/lib/sanitizeName";

function element<T extends HTMLElement>(id: string): T {
    return document.getElementById(id) as T;
}

const account = element<HTMLAnchorElement>("account");
const picture = element<HTMLImageElement>("picture");
const username = element("username");
const status = element("status");
const reason = element("reason");
const queue = element("queue");
const problem = element("problem");
const form = document.querySelector("form")!;
const { board, tags, askName, notifySaved, sounds, queueSize, server } =
    form.elements as unknown as Record<
        "tags" | "askName" | "notifySaved" | "sounds" | "queueSize" | "server",
        HTMLInputElement
    > & { board: HTMLSelectElement };

let settings: Settings;
let boards: Board[] | undefined;
let loggedIn = false;
let connecting = 0;

function change(changes: Partial<Settings>) {
    settings = { ...settings, ...changes };
    return saveSettings(settings);
}

/** Shows the account on the server, and if the server can be reached. */
async function connect() {
    const attempt = ++connecting;
    const address = settings.server;
    const site = siteOf(address);
    element<HTMLAnchorElement>("site").href = site;
    element("host").textContent = new URL(address).host;
    account.href = `${site}/login`;
    username.textContent = "Connecting";
    picture.hidden = true;
    reason.hidden = true;
    loggedIn = false;
    boards = undefined;
    showBoards();
    showStatus("checking", "Checking");

    try {
        const user = await getMe(address);
        // Another server was entered meanwhile.
        if (attempt !== connecting) return;
        loggedIn = user !== undefined;
        showStatus("online", "Online");
        if (!user) {
            username.textContent = "Log in";
            return;
        }
        void browser.runtime.sendMessage("upload-queue").catch(() => {});

        username.textContent = user.username;
        account.href = `${site}/user/${encodeURIComponent(user.username)}`;
        picture.onload = () => (picture.hidden = false);
        // Pictures that were uploaded have the path of the frontend.
        picture.src = /^https?:/.test(user.picture_url)
            ? user.picture_url
            : `${address}/user/${user.id}/picture`;

        const found = await getBoards(address, user.id);
        if (attempt !== connecting) return;
        boards = found;
        showBoards();
    } catch (error) {
        // Without the boards, the rest still works.
        if (attempt !== connecting || status.dataset.state === "online") return;
        username.textContent = "Not connected";
        account.href = site;
        const broken = error instanceof TryLaterError && error.reason === "broken";
        showStatus("offline", broken ? "Error" : "Offline");
        reason.textContent = (await hasAccess(address))
            ? error instanceof Error ? error.message : String(error)
            : "Chrome does not let the extension use this server.";
        reason.hidden = false;
    }
}

function accessTo(address: string) {
    const { protocol, hostname } = new URL(address);
    return { origins: [`${protocol}//${hostname}/*`] };
}

function hasAccess(address: string): Promise<boolean> {
    return browser.permissions.contains(accessTo(address));
}

function showStatus(state: "checking" | "online" | "offline", text: string) {
    status.dataset.state = state;
    status.textContent = text;
    void showQueue();
}

async function showQueue() {
    const count = await countWaiting();
    const offline = status.dataset.state === "offline";
    queue.hidden = count === 0 && !(offline && settings.queueSize > 0);
    queue.textContent =
        count === 0
            ? "Images you save now will wait and upload later."
            : `${count} ${count === 1 ? "image is" : "images are"} waiting ${
                  offline || loggedIn ? "to upload" : "for you to log in"
              }.`;
}

function showBoards() {
    const { boardId } = settings;
    const options = (boards ?? []).map(
        ({ id, name }) => new Option(name, String(id)),
    );
    if (boardId !== undefined && !boards?.some(({ id }) => id === boardId)) {
        options.push(
            new Option(boards ? "Board not found" : "Current board", String(boardId)),
        );
    }
    board.replaceChildren(new Option("None", ""), ...options);
    board.value = String(boardId ?? "");
}

function showSettings() {
    showBoards();
    tags.value = settings.tags.join(", ");
    askName.checked = settings.askName;
    notifySaved.checked = settings.notifySaved;
    sounds.checked = settings.sounds;
    queueSize.value = String(settings.queueSize);
    server.value = settings.server;
    server.placeholder = defaultSettings.server;
    problem.textContent = "";
}

// Text is saved while typing, because the popup may close at any time.
board.addEventListener("change", () =>
    change({ boardId: board.value ? Number(board.value) : undefined }),
);
tags.addEventListener("input", () =>
    change({
        tags: [
            ...new Set(tags.value.split(",").map(sanitizeName).filter(Boolean)),
        ],
    }),
);
tags.addEventListener("change", () => (tags.value = settings.tags.join(", ")));
askName.addEventListener("change", () => change({ askName: askName.checked }));
notifySaved.addEventListener("change", () =>
    change({ notifySaved: notifySaved.checked }),
);
sounds.addEventListener("change", () => change({ sounds: sounds.checked }));
queueSize.addEventListener("input", async () => {
    if (!queueSize.validity.valid) return;
    await change({ queueSize: queueSize.valueAsNumber });
    await showQueue();
});

// Only when it is complete, because it asks for access and connects.
server.addEventListener("change", async () => {
    const address = server.value.trim()
        ? parseServer(server.value)
        : defaultSettings.server;
    problem.textContent = address ? "" : "This is not a web address, like https://api.kartonko.lol";
    if (!address) return;
    server.value = address;
    if (address === settings.server) return;

    // Has to be asked before anything else is waited for. The browser may close
    // the popup for the question, so the address is saved meanwhile.
    const access = accessTo(address);
    const allowed = browser.permissions
        .request(access)
        .catch(() => browser.permissions.contains(access));
    // Boards belong to a server.
    await change({ server: address, boardId: undefined });
    await allowed;
    await connect();
});

// Enter in a field only ends the change.
form.addEventListener("submit", (event) => event.preventDefault());

element("reset").addEventListener("click", async () => {
    const moved = settings.server !== defaultSettings.server;
    await change({ ...defaultSettings, boardId: undefined });
    showSettings();
    if (moved) await connect();
    else await showQueue();
});

onQueueChange(() => void showQueue());
settings = await loadSettings();
showSettings();
await connect();
