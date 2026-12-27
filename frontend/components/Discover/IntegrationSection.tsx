"use client";

import { ChevronRight } from "lucide-react";
import { useTranslations } from "@/contexts/LocaleContext";
import { Account, Integration, Provider } from "./integrations/types";
import { list, primaryButton, rowButton, secondaryButton } from "@/components/controls";

interface Props {
    integration: Integration;
    /** Not there while it loads, and for integrations without accounts. */
    account?: Account;
    /** Kinds of sources that the user can add now. */
    available: string[];
    onProvider: (provider: Provider) => void;
    onAccount: () => void;
}

/** One integration in the menu, with what can be added from it. */
export default function IntegrationSection({ integration, account, available, onProvider, onAccount }: Props) {
    const { t } = useTranslations();
    const { id, icon: Icon, providers } = integration;
    const needsAccount = !!integration.account && !account?.connected;
    const about = integration.account && account && !account.available ? t("discover.notSetUp")
        : account?.connected ? t("discover.profile.connected", { name: account.name })
        : t(`discover.${id}.about`);

    return (
        <section aria-labelledby={`discover-${id}`} className={list}>
            <div className="flex items-center gap-3 bg-surface-10 px-3 py-3">
                <Icon size={18} strokeWidth={1.75} className="shrink-0" />
                <div className="flex-1 min-w-0">
                    <h4 id={`discover-${id}`} className="font-medium text-sm">{t(`discover.${id}`)}</h4>
                    <p className="text-muted-foreground text-xs">{about}</p>
                </div>
                {account?.available && (
                    <button type="button" onClick={onAccount} className={account.connected ? secondaryButton : primaryButton}>
                        {t(account.connected ? "discover.manage" : "discover.connect")}
                    </button>
                )}
            </div>
            {!needsAccount && providers.map((provider) => {
                const enabled = available.includes(provider.kind);
                return (
                    <button key={provider.kind} type="button" disabled={!enabled} onClick={() => onProvider(provider)} className={`min-h-14 ${rowButton}`}>
                        <provider.icon size={18} strokeWidth={1.75} className="text-muted-foreground shrink-0" />
                        <span className="flex-1 min-w-0">
                            <span className="block text-sm">{t(`discover.${provider.kind}`)}</span>
                            <span className="block text-muted-foreground text-xs">{enabled ? t(`discover.${provider.kind}.about`) : t("discover.notSetUp")}</span>
                        </span>
                        <ChevronRight size={16} className="text-muted-foreground shrink-0" />
                    </button>
                );
            })}
        </section>
    );
}
