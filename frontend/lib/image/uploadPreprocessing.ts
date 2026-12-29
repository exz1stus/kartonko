"use client";
import { toast } from "sonner";
import { sanitizeName } from "../sanitizeName";
import { declaredFormat, formatLabel } from "./imageFormats";
import { hashFile } from "./image";
import { getImageByHash } from "@/lib/api/generated/client";
import ApiError from "@/lib/api/error";
import { ImageMetadata } from "@/lib/api/generated/model";
import pLimit from "p-limit";
import { fileOrigin, setFileOrigin } from "./fileOrigins";

export function sanitizeNames(files: File[]): File[] {
    return files.map((file) => {
        const lastDotIndex = file.name.lastIndexOf(".");

        let baseName = file.name;
        let extension = "";

        if (lastDotIndex > 0) {
            baseName = file.name.substring(0, lastDotIndex);
            extension = file.name.substring(lastDotIndex);
        }
        const cleanBaseName = sanitizeName(baseName);
        const cleanName = `${cleanBaseName}${extension}`;
        if (cleanName === file.name) return file;
        const renamed = new File([file], cleanName, {
            type: file.type,
            lastModified: file.lastModified,
        });
        const origin = fileOrigin(file);
        if (origin) setFileOrigin(renamed, origin);
        return renamed;
    });
}
export function sanitizeFormats(files: File[]): File[] {
    return files.filter((file) => {
        const allowed = declaredFormat(file) !== undefined;
        if (!allowed) toast.error(`format ${formatLabel(file)} is not allowed`);
        return allowed;
    });
}

export async function checkForHashes(
    files: File[],
    onProgress: (completed: number) => void,
    /** Images that others share by link do not count, because the user should not learn of them. */
    userId?: number,
): Promise<{ ready: File[]; existing: ImageMetadata[]; hashes: Map<File, string> }> {
    let completed = 0;

    const tasks = files.map((file) =>
        limit(async () => {
            try {
                const hash = await hashFile(file);
                try {
                    const image = await getImageByHash(hash);
                    return { file, hash, existing: image.visibility === "public" || image.user_id === userId ? image : null };
                } catch (error) {
                    if (error instanceof ApiError && error.status === 404) return { file, hash, existing: null };
                    throw error;
                }
            } finally {
                completed++;
                onProgress(completed);
            }
        }),
    );

    const results = await Promise.all(tasks);
    const seenHashes = new Set<string>();
    const ready = results.filter((result) => {
        if (result.existing || seenHashes.has(result.hash)) return false;
        seenHashes.add(result.hash);
        return true;
    }).map((result) => result.file);
    return {
        ready,
        hashes: new Map(results.map(({ file, hash }) => [file, hash])),
        existing: results.map((result) => result.existing).filter((image): image is ImageMetadata => image !== null),
    };
}

const limit = pLimit(10);
