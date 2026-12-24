import { ComponentType } from "react";
import { LucideIcon, Megaphone, MessageCircle, Radio, Users, UsersRound } from "lucide-react";
import { DiscoverSource } from "@/lib/api/generated/model";
import TelegramChannels from "./TelegramChannels";
import TelegramChats from "./TelegramChats";
import TelegramGroup from "./TelegramGroup";

export interface ProviderFormProps {
    kind: Provider["kind"];
    /** What is in the feed now. */
    sources: DiscoverSource[];
    onAdded: (source: DiscoverSource) => void;
    /** Reads the sources again, for those that are not added here. */
    reload: () => Promise<void>;
    /** Leaves the form. */
    onDone: () => void;
}

interface Provider {
    /** As in the backend. The messages `discover.<kind>` and `discover.<kind>.about` describe it. */
    kind: "telegram_channel" | "telegram_group" | "telegram_dm" | "telegram_my_group" | "telegram_my_channel";
    icon: LucideIcon;
    /** The options for adding something from this provider. */
    Form: ComponentType<ProviderFormProps>;
    /** Only shown to users with a connected Telegram account. */
    needsProfile?: boolean;
    /** Message to confirm before a source is removed. */
    removeWarning?: "discover.telegram_group.remove";
}

/** What a feed can be made of. A new provider needs an entry here. */
export const providers: Provider[] = [
    { kind: "telegram_channel", icon: Megaphone, Form: TelegramChannels },
    { kind: "telegram_group", icon: Users, Form: TelegramGroup, removeWarning: "discover.telegram_group.remove" },
    { kind: "telegram_dm", icon: MessageCircle, Form: TelegramChats, needsProfile: true },
    { kind: "telegram_my_group", icon: UsersRound, Form: TelegramChats, needsProfile: true },
    { kind: "telegram_my_channel", icon: Radio, Form: TelegramChats, needsProfile: true },
];
