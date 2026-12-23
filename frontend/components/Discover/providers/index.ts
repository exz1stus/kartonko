import { ComponentType } from "react";
import { LucideIcon, Megaphone, Users } from "lucide-react";
import { DiscoverSource } from "@/lib/api/generated/model";
import TelegramChannels from "./TelegramChannels";
import TelegramGroup from "./TelegramGroup";

export interface ProviderFormProps {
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
    kind: "telegram_channel" | "telegram_group";
    icon: LucideIcon;
    /** The options for adding something from this provider. */
    Form: ComponentType<ProviderFormProps>;
    /** Message to confirm before a source is removed. */
    removeWarning?: "discover.telegram_group.remove";
}

/** What a feed can be made of. A new provider needs an entry here. */
export const providers: Provider[] = [
    { kind: "telegram_channel", icon: Megaphone, Form: TelegramChannels },
    { kind: "telegram_group", icon: Users, Form: TelegramGroup, removeWarning: "discover.telegram_group.remove" },
];
