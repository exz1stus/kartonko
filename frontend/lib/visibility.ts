import type { AccessVisibility } from "@/lib/api/generated/model";

/** From nobody to everybody. */
export const visibilities = ["private", "unlisted", "public"] as const satisfies readonly AccessVisibility[];

/**
 * The image optimizer reads files without the cookies of the user, so it cannot
 * see private ones. It would also keep a copy.
 */
export const skipsOptimizer = ({ visibility }: { visibility: AccessVisibility }) => visibility === "private";
