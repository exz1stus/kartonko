import { DiscoverSource } from "@/lib/api/generated/model";
import telegram from "./telegram";
import telegramAccount from "./telegramAccount";
import web from "./web";
import { Integration } from "./types";

/** What a feed can be made of. A new integration needs a folder and an entry here. */
export const integrations: Integration[] = [telegram, telegramAccount, web];

/** Where a source is from, or nothing if this version does not know its provider. */
export function originOf(source: DiscoverSource) {
    for (const integration of integrations) {
        const provider = integration.providers.find(({ kind }) => kind === source.provider);
        if (provider) return { integration, provider };
    }
}
