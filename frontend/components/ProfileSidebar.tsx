"use client";

import Link from "next/link";
import { useState } from "react";
import BoardPreview from "@/components/Boards/BoardPreview";
import TimeField from "@/components/TimeField";
import { useTranslations } from "@/contexts/LocaleContext";
import { BoardResponse } from "@/lib/api/generated/model";

const SHOWN_BOARDS = 5;

interface Props {
    joinedAt: string;
    /** Left out if it could not be loaded. */
    imageCount?: number;
    boards: BoardResponse[];
    /** There are more boards than the ones given. */
    moreBoards: boolean;
}

export default function ProfileSidebar({ joinedAt, imageCount, boards, moreBoards }: Props) {
    const { t } = useTranslations();
    const [showAll, setShowAll] = useState(false);
    const boardCount = `${boards.length}${moreBoards ? "+" : ""}`;

    return (
        <aside className="lg:top-6 lg:sticky flex flex-col gap-6 lg:order-2 lg:self-start min-w-0">
            <dl className="items-baseline gap-x-4 gap-y-2 grid grid-cols-[1fr_auto] [&_dd]:font-medium [&_dd]:text-right [&_dd]:tabular-nums [&_dt]:text-muted-foreground">
                {imageCount !== undefined && (
                    <>
                        <dt>{t("profile.images")}</dt>
                        <dd className="text-xl">{imageCount}</dd>
                    </>
                )}
                <dt>{t("nav.boards")}</dt>
                <dd className="text-xl">{boardCount}</dd>
                <dt>{t("profile.joined")}</dt>
                <dd><TimeField time={joinedAt} /></dd>
            </dl>

            {boards.length > 0 && (
                <section className="flex flex-col gap-2 pt-5 border-surface-20 border-t">
                    <h2 className="font-semibold text-sm">{t("nav.boards")}</h2>
                    <ul className="flex flex-col gap-1 -mx-2 max-h-[50svh] overflow-y-auto scrollbar-thin">
                        {(showAll ? boards : boards.slice(0, SHOWN_BOARDS)).map((board) => (
                            <li key={board.id}>
                                <Link
                                    href={`/board/${encodeURIComponent(board.slug)}`}
                                    className="flex items-center gap-3 hover:bg-surface-20 p-2 rounded-lg transition-colors"
                                >
                                    <BoardPreview
                                        board={board}
                                        className="gap-px grid grid-cols-2 grid-rows-2 rounded-md size-12 overflow-hidden shrink-0 [&_svg]:size-3"
                                    />
                                    <span className="min-w-0">
                                        <span className="block font-medium truncate">{board.name}</span>
                                        <span className="block text-muted-foreground text-sm">
                                            {board.image_count} {board.image_count === 1 ? t("common.image") : t("common.images")}
                                        </span>
                                    </span>
                                </Link>
                            </li>
                        ))}
                    </ul>
                    {!showAll && boards.length > SHOWN_BOARDS && (
                        <button
                            type="button"
                            onClick={() => setShowAll(true)}
                            className="self-start text-muted-foreground hover:text-foreground text-sm hover:underline"
                        >
                            {t("profile.showAllBoards", { count: boardCount })}
                        </button>
                    )}
                </section>
            )}
        </aside>
    );
}
