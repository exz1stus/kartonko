# Telegram profiles on the discover page

**Why:** The web preview only has public channels, and the bot only sees groups
that it was added to, from then on. Direct messages, old images of groups and
private channels need the account of the user. So a user can connect one with a QR
code, and the backend reads it with the protocol of the apps (MTProto, `gotd/td`).

**Consequences:**

- Telegram has no smaller permission than the whole account. Sessions are
  encrypted with `TELEGRAM_SESSION_KEY`, bound to the user. The backend only
  reads, and does not mark anything as read. Whoever has both the database and the
  key can use the accounts.
- The QR code is only created after a click, and the login ends when the form is
  closed, because whoever scans the code signs in.
- The ref of a chat names the user and the account. Pages are cached by ref, so
  private chats of two users never share anything, and `Allowed` refuses the refs
  of others. After disconnecting, the sources are removed.
- The feed asks for the newest page every 3 seconds, which Telegram would answer
  with a limit. Pages are kept for a minute, or until Telegram sends an update for
  the chat. If Telegram asks to wait, the whole account waits.
- Photos and images sent as files need two searches, which are merged by page.
- The grid loads a smaller version that Telegram already has (`thumb`), and the
  original (`raw`) only opens in the preview. Files are passed on in parts.
- Uploads from these chats are named `telegram_<message>`: refs have IDs of the
  account, titles can be names of people, and others see the names of images.
- Images that disappear after a time are left out: Telegram forbids keeping them.
- When a group became a supergroup, its older messages stayed in the old group,
  which is not listed anymore. They are missing.
- An account is connected while it is used and 10 minutes longer. Two backends must
  not share one database, because Telegram ends a session that is used twice.
- `gotd/td` is at the last version for Go 1.25.
