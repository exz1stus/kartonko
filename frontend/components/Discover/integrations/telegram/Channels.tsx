import RefsForm from "../RefsForm";
import { ProviderFormProps } from "../types";

/** Adds one or more public channels. */
export default function TelegramChannels(props: ProviderFormProps) {
    return <RefsForm {...props} label="discover.telegram_channel.label" submit="discover.telegram_channel.add" placeholder={"@wallpapers\nhttps://t.me/telegram"} />;
}
