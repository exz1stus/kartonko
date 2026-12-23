import AuthGuard from "@/components/AuthGuard";
import Discover from "@/components/Discover/Discover";

export default function DiscoverPage() {
    return (
        <AuthGuard>
            <Discover />
        </AuthGuard>
    );
}
