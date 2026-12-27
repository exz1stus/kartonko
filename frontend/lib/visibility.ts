import type { AccessVisibility } from "@/lib/api/generated/model";

/** From everybody to nobody. The first one is the default. */
export const visibilities = ["public", "unlisted", "private"] as const satisfies readonly AccessVisibility[];

/**
 * The image optimizer reads files without the cookies of the user, so it cannot
 * see private ones. It would also keep a copy.
 */
export const skipsOptimizer = ({ visibility }: { visibility: AccessVisibility }) => visibility === "private";
