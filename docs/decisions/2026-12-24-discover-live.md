# Reading discover sources live

**Why:** Edited and deleted posts should show at once, so posts are not copied
into the database. Only the followed sources and the saved items are stored.

Telegram has no push for channels that somebody else runs: bots only get posts
of channels where they are an admin, and are not told about deleted ones. So the
backend reads the public preview (`t.me/s/<channel>`) every 3 seconds while
somebody watches, with one loop per channel, and sends changes to browsers as
server-sent events. The event is the whole newest page, not a difference, so a
browser that connects again needs nothing else.

**Consequences:**

- The preview is an unofficial page. If its HTML changes, sources show as not up
  to date, and `backend/internal/discover/telegram/parse.go` has to follow.
- Photos are at most 800px, and videos and files are left out. Reading the
  originals needs a provider that is logged in to a Telegram account.
- A page has a time range (`since`, `until`). An item missing inside it was
  deleted; one outside it was only pushed out. See `frontend/lib/discover/feed.ts`.
- All sources of a user share one stream, because browsers open only about 6
  connections to a site. Reads are at least 0.5 seconds apart on average, so 20
  open channels are read every 10 seconds instead of every 3.
- The list of all sources only goes back to where every source is loaded.
- Older pages are read again by the browser every 30 seconds while on screen.
- The frontend proxy has to pass on that a browser left, or the loops never stop.
- Discord fits `discover.Provider`. Telegram groups do not have a history that
  bots can read, so that provider has to store messages itself.
- Files are only downloaded from the hosts in `telegram.go`, also after redirects.
