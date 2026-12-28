"use server";
import { getMe } from "../api/generated/server";
import { UserDataResponse } from "../api/generated/model";
import ApiError from "../api/error";

export async function getLoggedUser(): Promise<UserDataResponse | null> {
    try {
        return await getMe({ credentials: "include" });
    } catch (error) {
        console.log("CAUGHT:", error);
        // 503 means that the database is down. Pages still work without a user.
        if (error instanceof ApiError && (error.status === 401 || error.status === 503)) {
            return null;
        }

        throw error;
    }
}
