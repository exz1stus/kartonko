import { Globe, Rss } from "lucide-react";
import { Integration } from "../types";
import Feeds from "./Feeds";

/** Websites with an RSS or Atom feed. */
const web: Integration = {
    id: "web",
    icon: Globe,
    providers: [{ kind: "rss", icon: Rss, Form: Feeds }],
};
export default web;
