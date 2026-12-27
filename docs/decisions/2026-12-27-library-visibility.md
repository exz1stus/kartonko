# Every user has a library, private by default

**Why:** Kartonko was one public board. Collecting from chats and feeds on its own
only works if people do not publish everything they collect.

**How:** Images and boards are private, unlisted or public. The viewer is in the
context (`backend/internal/access`), and repositories filter by it. Code without a
viewer only sees public things, so forgetting it hides too much instead of too
little. Background work says so with `access.System`.

**Consequences:**

- Images from before stay public. New ones use the default of the user, which is
  private.
- Moderators do not see private things of others.
- An unlisted image only opens by its hash (`/image/hash/<hash>`), because IDs can
  be counted. By ID and name it does not exist for others. Unlisted boards have a
  random slug, and requests by ID need it as `key`.
- Names and hashes are unique per user. A file in storage goes away with the last
  image that uses it. Duplicate checks only look at the own library, or they would
  tell what others have.
- `GET /image/name/<name>` returns the own image first, then the oldest visible
  one. Links therefore carry the ID (`/image/<name>?id=<id>`).
- The image optimizer of Next.js reads files without cookies, so private images
  skip it (`frontend/lib/visibility.ts`). It may still have smaller copies of an
  image that was public before, until they expire.
