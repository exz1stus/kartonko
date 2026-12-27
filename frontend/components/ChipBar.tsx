import { ReactNode } from "react";
import { bar } from "./controls";

interface Props {
    /** The chip for everything. */
    first: ReactNode;
    /** What the other chips are. */
    label: string;
    children: ReactNode;
    /** Opens the settings of what the chips are for. */
    action?: ReactNode;
}

/** Chooses what the gallery below shows. */
export default function ChipBar({ first, label, children, action }: Props) {
    return (
        <div className={bar}>
            {first}
            <div
                role="group"
                aria-label={label}
                // Lets a normal mouse wheel scroll it sideways.
                onWheel={(event) => { if (!event.deltaX) event.currentTarget.scrollLeft += event.deltaY; }}
                className="flex flex-1 items-center gap-1 px-2 border-surface-20 border-l min-w-0 h-9 overflow-x-auto [scrollbar-width:thin]"
            >
                {children}
            </div>
            {action}
        </div>
    );
}
