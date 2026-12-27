"use client";
import { usePathname } from "next/navigation";
import { useRouter } from "next/navigation";
import {
    useState,
    useEffect,
    useCallback,
    createContext,
    useContext,
} from "react";
import { UserDataResponse } from "@/lib/api/generated/model/userDataResponse";
import { getMe, postLogout } from "@/lib/api/generated/client";
import ApiError from "@/lib/api/error";
import { forgetAll } from "@/lib/gallery/memory";

interface AuthContextType {
    user: UserDataResponse | null;
    /** Shows changes that were saved elsewhere. */
    updateUser: (user: UserDataResponse) => void;
    login: (redirectPath?: string) => void;
    logout: () => void;
    loading: boolean;
}

const AuthContext = createContext<AuthContextType | undefined>(undefined);

export const AuthProvider: React.FC<React.PropsWithChildren<{}>> = ({
    children,
}) => {
    const auth = useProvideAuth();
    useEffect(() => {
        const pageLeave = async () => {
            //unsaved changes
        };

        const handleWindowClose = (e: BeforeUnloadEvent) => {
            pageLeave();
        };
        const handleBrowseAway = () => {
            pageLeave();
        };

        window.addEventListener("beforeunload", handleWindowClose);
        return () => {
            window.removeEventListener("beforeunload", handleWindowClose);
        };
    }, []);

    return <AuthContext.Provider value={auth}>{children}</AuthContext.Provider>;
};

export const useAuth = () => {
    const context = useContext(AuthContext);
    if (!context) throw new Error("useAuth must be inside AuthProvider");
    return context;
};

const useProvideAuth = () => {
    const [user, setUser] = useState<UserDataResponse | null>(null);
    const [loading, setLoading] = useState(true);
    const router = useRouter();
    const pathname = usePathname();

    const fetchUser = useCallback(async () => {
        setLoading(true);
        try {
            const user = await getMe({ credentials: "include" });
            setUser(user);
        } catch (error) {
            if (error instanceof ApiError && error.status === 401) {
                setUser(null);
                return;
            }

            throw error;
        } finally {
            setLoading(false);
        }
    }, []);

    useEffect(() => {
        fetchUser();
    }, [fetchUser, pathname]);

    const login = (redirect?: string) => {
        const API_ORIGIN = process.env.NEXT_PUBLIC_API_ORIGIN;
        const FRONTEND_URI = process.env.NEXT_PUBLIC_FRONTEND_URI;
        const redirectPath = redirect || pathname || "/";

        window.location.href = `${API_ORIGIN}/auth/google?redirect=${encodeURIComponent(
            `${FRONTEND_URI}${redirectPath}`,
        )}`;
    };

    const logout = async () => {
        await postLogout();
        forgetAll();
        setUser(null);
        router.refresh();
    };

    return { user, updateUser: setUser, loading, login, logout };
};
