import { MessageCircle, Radio, UserRound, UsersRound } from "lucide-react";
import { getDiscoverTelegramProfile } from "@/lib/api/generated/client";
import { Integration } from "../types";
import Chats from "./Chats";
import SignIn from "./SignIn";

/** The chats of the user's own Telegram account, read with MTProto. */
const telegramAccount: Integration = {
    id: "telegram_account",
    icon: UserRound,
    providers: [
        { kind: "telegram_dm", icon: MessageCircle, Form: Chats },
        { kind: "telegram_my_group", icon: UsersRound, Form: Chats },
        { kind: "telegram_my_channel", icon: Radio, Form: Chats },
    ],
    account: { load: getDiscoverTelegramProfile, Form: SignIn },
};
export default telegramAccount;
