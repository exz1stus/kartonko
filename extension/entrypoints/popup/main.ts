import { parseServer, siteOf } from "@/lib/address";
import { type Board, getBoards, getMe } from "@/lib/api";
import {
    DEFAULT_SERVER,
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
const target = element("target");
const dialog = element<HTMLDialogElement>("settings");
const problem = element("problem");
const form = dialog.querySelector("form")!;
const { board, tags, askName, notifySaved, server } =
    form.elements as unknown as Record<
        "tags" | "askName" | "notifySaved" | "server",
        HTMLInputElement
    > & { board: HTMLSelectElement };

let settings: Settings;
let boards: Board[] | undefined;

async function show() {
    const site = siteOf(settings.server);
    element<HTMLAnchorElement>("site").href = site;
    element("server").textContent = new URL(settings.server).host;
    account.href = `${site}/login`;
    username.textContent = "Connecting…";
    picture.hidden = true;
    boards = undefined;
    showTarget();

    try {
        const user = await getMe(settings.server);
        if (!user) {
            username.textContent = "Not logged in, click to log in";
            return;
        }
        username.textContent = user.username;
        account.href = `${site}/user/${encodeURIComponent(user.username)}`;
        // Pictures that were uploaded have the path of the frontend.
        picture.src = /^https?:/.test(user.picture_url)
            ? user.picture_url
            : `${settings.server}/user/${user.id}/picture`;
        picture.onload = () => (picture.hidden = false);
        boards = await getBoards(settings.server, user.id);
        showTarget();
    } catch {
        username.textContent = "Cannot reach the server";
        account.href = site;
    }
}

function showTarget() {
    const { boardId } = settings;
    const name = boards?.find(({ id }) => id === boardId)?.name;
    const parts = [
        boardId === undefined
            ? "No board"
            : (name ?? (boards ? "Board not found" : "Board …")),
        settings.tags.length > 0 ? settings.tags.join(", ") : "no tags",
    ];
    target.textContent = `Saves to: ${parts.join(" · ")}`;
    showBoards();
}

function showBoards() {
    const { boardId } = settings;
    // The list may arrive after the user already chose something.
    const chosen = dialog.open ? board.value : String(boardId ?? "");
    const options = (boards ?? []).map(
        ({ id, name }) => new Option(name, String(id)),
    );
    // Without the list, the choice must survive saving the other settings.
    if (boardId !== undefined && !boards?.some(({ id }) => id === boardId)) {
        options.push(
            new Option(boards ? "Board not found" : "Current board", String(boardId)),
        );
    }
    board.replaceChildren(new Option("None", ""), ...options);
    board.value = chosen;
}

element("open-settings").addEventListener("click", () => {
    showBoards();
    tags.value = settings.tags.join(", ");
    askName.checked = settings.askName;
    notifySaved.checked = settings.notifySaved;
    server.value = settings.server;
    server.placeholder = DEFAULT_SERVER;
    problem.textContent = "";
    dialog.showModal();
});

element("cancel").addEventListener("click", () => dialog.close());

form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const address = server.value.trim()
        ? parseServer(server.value)
        : DEFAULT_SERVER;
    if (!address) {
        problem.textContent = "The server is not a valid address.";
        server.focus();
        return;
    }

    // Has to be asked before anything else is waited for. The browser may close
    // the popup for the question, so the settings are saved meanwhile.
    const { protocol, hostname } = new URL(address);
    const access = { origins: [`${protocol}//${hostname}/*`] };
    const allowed = browser.permissions
        .request(access)
        .catch(() => browser.permissions.contains(access));
    const moved = address !== settings.server;
    settings = {
        server: address,
        // Boards belong to a server.
        boardId: moved || !board.value ? undefined : Number(board.value),
        tags: [
            ...new Set(tags.value.split(",").map(sanitizeName).filter(Boolean)),
        ],
        askName: askName.checked,
        notifySaved: notifySaved.checked,
    };
    await saveSettings(settings);

    if (await allowed) dialog.close();
    else problem.textContent = "Chrome has no access to this server.";
    if (moved) {
        board.value = "";
        await show();
    } else {
        showTarget();
    }
});

settings = await loadSettings();
await show();
