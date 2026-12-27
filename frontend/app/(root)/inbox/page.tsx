import AuthGuard from "@/components/AuthGuard";
import Inbox from "@/components/Inbox";

export default function InboxPage() {
    return (
        <AuthGuard>
            <title>Inbox | kartonko</title>
            <Inbox />
        </AuthGuard>
    );
}
