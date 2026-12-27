import { Megaphone, Send, Users } from "lucide-react";
import { Integration } from "../types";
import Channels from "./Channels";
import Group from "./Group";

/** What Telegram shows without an account: public pages, and groups with the bot. */
const telegram: Integration = {
    id: "telegram",
    icon: Send,
    providers: [
        { kind: "telegram_channel", icon: Megaphone, Form: Channels },
        { kind: "telegram_group", icon: Users, Form: Group, removeWarning: "discover.telegram_group.remove" },
    ],
};
export default telegram;
