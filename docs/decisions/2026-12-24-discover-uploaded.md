# Marking feed images that are already uploaded

**Why:** An item only knew the image it was saved as from the feed. The same
picture uploaded by hand, by the bot or from another channel had no mark.

**How:** The backend hashes each preview after sending it and keeps the
perceptual hash in memory and in `discover_item_hashes`. The browser asks which of the loaded images match
(`GET /discover/sources/{id}/uploaded`), a few at once because an answer waits for
the slowest image, and again every 30
seconds for those on screen, so new uploads show up.

Hashing an 800x600 preview takes about 10 ms, a 12 megapixel original 170 ms.
Comparing with 100,000 images takes less than 0.1 ms, so only previews are hashed,
two at a time, and nobody waits for them.

**Consequences:**

- It is a hint, but looks the same as an item that was saved from the feed: a green
  outline with a tick. Only the text of the link tells them apart. Saving still compares the images properly, see
  `2026-12-23-duplicate-images.md`.
- Crops, mirrored copies and heavy edits are not marked. Memes with the same
  template may be marked by mistake. Hashes may differ in 6 bits; the closest
  different images among 159 stored ones differed in 14.
- The table is there because hashes were lost on every restart. The browser still
  had the previews, so the backend downloaded each again, and marks took up to a
  minute. Rows only have digests of the item and its address, and are deleted
  after 30 days.

**Later:** Private images of others are left out since `2026-12-27-library-visibility.md`.
