# Integrations and duplicate sources on the discover page

**Why:** The same Telegram channel can be reached through its public page and
through the account of the user, and a group through the bot and the account.
Their refs have nothing in common (a name, or IDs of the account), so a channel
could be added twice, and the list of the account showed it as not added.

**How:** `discover.Provider` has a `Key`, which names what a ref stands for:
`telegram:channel:<id>`. The bot and the account have the ID in the ref. The web
preview has it in the token that counts views (`data-view` of a post), because
names can change. The key is stored with the source.

- Following something that is already there with the same key returns the source
  that is there.
- Sources from before this have no key. It is looked up when the list is read,
  and again after 10 minutes if that fails. Until then they count as different.
- Those that were already added twice stay, but only one is shown in the feed
  (`duplicate_of`). The one of the account wins, because it has the original
  files and old images. If it goes away, the other one is shown again.
- To change from the public page to the account, remove the source and add it again.
- Channels without any post have no key.

**Integrations:** The menu has one section for each integration, from
`frontend/components/Discover/integrations/`. Telegram without an account and the
Telegram account (MTProto) are two of them, because only the second needs to sign
in and gives access to private chats. A new one needs a folder with its forms, an
entry in `index.ts`, and a `discover.Provider` in the backend with keys that start
with its own name.
