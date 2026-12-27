# Images are shared by default, and can be private

**Why:** Kartonko is for sharing one collection between people. Some of what is
collected from chats and feeds is still not for everybody.

**How:** Images and boards are private, unlisted or public. The viewer is in the
context (`backend/internal/access`), and repositories filter by it. Code without a
viewer only sees public things, so forgetting it hides too much instead of too
little. Background work says so with `access.System`.

**Consequences:**

- New images and boards use the default of the user, which is public.
- What a user uploads or saves is public, also from a private chat: they chose that
  image. The chat and the text stay hidden, because its origin is not public.
- A sync adds images that nobody looked at. They are private if the board is, or if
  the source is a private chat or a feed whose address may have a password, unless
  the user chose a visibility (`Service.syncVisibility`).
- Galleries leave out private and unlisted images of the user too, or they would
  look shared (`withoutHidden` in `frontend/lib/query.ts`). "Show hidden" on the own
  profile and a search with `visibility:` show them. Boards and the list to add
  images from still have them, because they can be put on a board.
- Moderators do not see private things of others.
- An unlisted image only opens by its hash (`/image/hash/<hash>`), because IDs can
  be counted. By ID and name it does not exist for others. Unlisted boards have a
  random slug, and requests by ID need it as `key`.
- Duplicate checks look at everything that the user can find, so nothing is shared
  twice. Private and unlisted images of others are left out, or the check would
  tell what they have. The same file can therefore exist twice, and names and
  hashes are only unique per user. A file in storage goes away with the last image
  that uses it.
- `GET /image/name/<name>` returns the own image first, then the oldest visible
  one. Links therefore carry the ID (`/image/<name>?id=<id>`).
- The image optimizer of Next.js reads files without cookies, so private images
  skip it (`frontend/lib/visibility.ts`). It may still have smaller copies of an
  image that was public before, until they expire.
