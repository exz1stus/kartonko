import RefsForm from "../RefsForm";
import { ProviderFormProps } from "../types";

/** Adds one or more RSS or Atom feeds, or pages that name theirs. */
export default function Feeds(props: ProviderFormProps) {
    return <RefsForm {...props} label="discover.rss.label" submit="discover.rss.add" placeholder={"https://example.com/feed.xml\nhttps://example.com/blog"} />;
}
