/** Reads the address of a server as people type it. Nothing if it is not one. */
export function parseServer(value: string): string | undefined {
    const text = value.trim();
    const isLocal = /^(localhost|127\.0\.0\.1)(:|\/|$)/.test(text);
    const address = /^[a-z]+:\/\//i.test(text)
        ? text
        : `${isLocal ? "http" : "https"}://${text}`;
    if (!URL.canParse(address)) return undefined;
    const url = new URL(address);
    return /^https?:$/.test(url.protocol) ? url.origin : undefined;
}

/** The site of a server: api.example.com belongs to example.com, and
 * localhost:3000 of the dev stack to localhost. */
export function siteOf(server: string): string {
    const { protocol, hostname } = new URL(server);
    return `${protocol}//${hostname.replace(/^api\./, "")}`;
}
