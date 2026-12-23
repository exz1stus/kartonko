"use client";

import { useState } from "react";
import { getGetDiscoverSourceIconUrl } from "@/lib/api/generated/client";
import { DiscoverSource } from "@/lib/api/generated/model";

/** Picture of a source, or its first letter if it has none. */
export default function SourceIcon({ source, className = "size-6" }: { source: DiscoverSource; className?: string }) {
    const [failed, setFailed] = useState(false);
    const shape = `shrink-0 rounded-full ${className}`;
    if (failed)
        return <span aria-hidden="true" className={`inline-flex items-center justify-center bg-surface-30 text-xs font-semibold uppercase ${shape}`}>{[...source.title][0]}</span>;
    // eslint-disable-next-line @next/next/no-img-element
    return <img src={`/api${getGetDiscoverSourceIconUrl(source.id)}`} alt="" onError={() => setFailed(true)} className={`object-cover ${shape}`} />;
}
