import type { MessageKey } from "@/contexts/LocaleContext";

const known = ["telegram_channel", "telegram_group", "telegram_dm", "telegram_my_group", "telegram_my_channel", "rss", "url"] as const;

/** Message with the name of a kind of source. */
export const providerName = (provider: string): MessageKey => {
    const kind = known.find((name) => name === provider);
    return kind ? `discover.${kind}` : "origin.unknown";
};
