# Telegram groups on the discover page

**Why:** Groups have no public page, and bots cannot read old messages. So the
Telegram bot has to be in the group, and what it receives has to be stored.

Only one program can ask Telegram for the updates of a bot, and `tgbot` already
does. It passes group updates on to the backend (`POST
/discover/telegram/updates`), with a secret that both compute from `BOT_TOKEN`.
The backend stores the file IDs, not the files.

A user connects a group with a link that adds the bot. The link has a signed code
that names the user and works for 15 minutes. The ID of a group alone is not
enough to follow it, because groups are private.

**Consequences:**

- Only images sent after a group was connected are shown.
- By default a bot sees messages only if it is an admin of the group. Turning
  off its privacy mode in @BotFather lifts that for groups it joins afterwards.
- Telegram does not tell bots about deleted messages, so deleted images stay.
- Bots can download files up to 20 MB.
- Somebody who leaves the group loses access within 5 minutes. Telegram only
  promises to tell who is a member if the bot is an admin. If it does not
  answer, the user keeps access.
- Admins who post anonymously cannot be checked, so they keep access until the
  bot is removed.
- If nobody follows a group anymore, or the bot is removed from it, its stored
  images are deleted. Saved ones stay.
- `tgbot` waits while the backend is down, so that no images are lost. Inline
  search needs the backend anyway.
- With another `BOT_TOKEN` the stored file IDs stop working.
- Old images need a connected account, see
  `2026-12-24-discover-telegram-profile.md`.
