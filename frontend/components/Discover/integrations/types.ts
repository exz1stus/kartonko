import { ComponentType } from "react";
import { LucideIcon } from "lucide-react";
import { DiscoverSource } from "@/lib/api/generated/model";

/** Kinds of sources, as in the backend. The messages `discover.<kind>` and `discover.<kind>.about` describe them. */
export type ProviderKind = "telegram_channel" | "telegram_group" | "telegram_dm" | "telegram_my_group" | "telegram_my_channel" | "rss";

export interface ProviderFormProps {
    kind: ProviderKind;
    /** What is in the feed now. */
    sources: DiscoverSource[];
    /** Also for a source that was there already. */
    onAdded: (source: DiscoverSource) => void;
    /** Reads the sources again, for those that are not added here. */
    reload: () => Promise<void>;
    /** Leaves the form. */
    onDone: () => void;
}

export interface Provider {
    kind: ProviderKind;
    icon: LucideIcon;
    /** The options for adding something from this provider. */
    Form: ComponentType<ProviderFormProps>;
    /** Message to confirm before a source is removed. */
    removeWarning?: "discover.telegram_group.remove";
}

export interface Account {
    /** Accounts can be connected on this server. */
    available: boolean;
    connected: boolean;
    name: string;
}

export interface AccountFormProps {
    /** Reads the feed again, because other providers and sources are there now. */
    reload: () => Promise<void>;
}

/** A service, or one way to reach it. Each has its own folder and section in the menu. */
export interface Integration {
    /** The messages `discover.<id>` and `discover.<id>.about` describe it. */
    id: "telegram" | "telegram_account" | "web";
    icon: LucideIcon;
    providers: Provider[];
    /** For an integration that only works after signing in. */
    account?: {
        load: () => Promise<Account>;
        /** Connects the account, or disconnects it. */
        Form: ComponentType<AccountFormProps>;
    };
}
