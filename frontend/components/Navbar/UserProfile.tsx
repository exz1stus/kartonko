"use client";

import Link from "next/link";
import { LogOut, User } from "lucide-react";
import { DropdownMenu } from "radix-ui";
import ProfileImage from "@/components/ProfileImage";
import { useAuth } from "@/contexts/AuthContext";
import { useTranslations } from "@/contexts/LocaleContext";
import { UserDataResponse } from "@/lib/api/generated/model";

const item = "flex items-center gap-3 px-3 rounded-lg outline-none h-10 text-sm opacity-100! cursor-pointer data-[highlighted]:bg-surface-20";

/** The picture of the user in the top bar, with a menu under it. */
export default function UserProfile({ user }: { user: UserDataResponse }) {
    const { t } = useTranslations();
    const { logout } = useAuth();
    return (
        <DropdownMenu.Root>
            <DropdownMenu.Trigger aria-label={user.username} title={user.username} className="rounded-full outline-none focus-visible:ring-2 focus-visible:ring-ring data-[state=open]:ring-2 data-[state=open]:ring-primary-0 size-10 cursor-pointer shrink-0">
                <ProfileImage src={user.picture_url} size={40} className="rounded-full size-full object-cover" />
            </DropdownMenu.Trigger>
            {/* Outside of the top bar, which is under other parts of the page. */}
            <DropdownMenu.Portal>
                <DropdownMenu.Content align="end" sideOffset={10} collisionPadding={8} className="z-50 bg-surface-0 shadow-xl p-1.5 border border-surface-30 rounded-xl w-56 max-w-[calc(100vw-1rem)] text-foreground">
                    <DropdownMenu.Label className="px-3 py-2 font-medium truncate">{user.username}</DropdownMenu.Label>
                    <DropdownMenu.Separator className="mx-1.5 mb-1.5 bg-surface-20 h-px" />
                    <DropdownMenu.Item asChild>
                        <Link href={`/user/${encodeURIComponent(user.username)}`} className={item}><User size={16} aria-hidden="true" />{t("nav.profile")}</Link>
                    </DropdownMenu.Item>
                    <DropdownMenu.Item onSelect={() => void logout()} className={item}><LogOut size={16} aria-hidden="true" />{t("nav.logout")}</DropdownMenu.Item>
                </DropdownMenu.Content>
            </DropdownMenu.Portal>
        </DropdownMenu.Root>
    );
}
