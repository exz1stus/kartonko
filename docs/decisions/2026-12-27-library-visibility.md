# Images are shared by default, and can be private

**Why:** Kartonko is for sharing one collection between people. Some of what is
collected from chats and feeds is still not for everybody.

**How:** Images and boards are private, unlisted or public. The viewer is in the
context (`backend/internal/access`), and repositories filter by it. Code without a
viewer only sees public things, so forgetting it hides too much instead of too
little. Background work says so with `access.System`.

**Consequences:**

- New images and boards use the default of the user, which is public.
- Images of private chats, and of feeds whose address may have a password, are
  private whatever the default is. Only a visibility that the user chose for them
  shares them (`Service.Secret` in `backend/internal/discover`). The upload queue
  has a separate choice for them.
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
