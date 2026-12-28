"use client";

import { useMarquee } from "@/lib/image/gallerySweep";

export default function SelectionMarquee() {
    const bounds = useMarquee((state) => state.bounds);
    if (!bounds) return null;
    return <div
        aria-hidden="true"
        className="top-0 left-0 z-[100] fixed border rounded-xs pointer-events-none gallery-selection-marquee"
        style={{ transform: `translate(${bounds.left}px, ${bounds.top}px)`, width: bounds.width, height: bounds.height }}
    />;
}
