# Marking feed images that are already uploaded

**Why:** An item only knew the image it was saved as from the feed. The same
picture uploaded by hand, by the bot or from another channel had no mark.

**How:** The backend hashes each preview after sending it and keeps the
perceptual hash in memory. The browser asks which of the loaded images match
(`GET /discover/sources/{id}/uploaded`), up to 50 at once, and again every 30
seconds for those on screen, so new uploads show up.

Hashing an 800x600 preview takes about 10 ms, a 12 megapixel original 170 ms.
Comparing with 100,000 images takes less than 0.1 ms, so only previews are hashed,
two at a time, and nobody waits for them.

**Consequences:**

- It is a hint, with a dashed outline. A solid one means that the item was saved
  from the feed. Saving still compares the images properly, see
  `2026-12-23-duplicate-images.md`.
- Crops, mirrored copies and heavy edits are not marked. Memes with the same
  template may be marked by mistake. Hashes may differ in 6 bits; the closest
  different images among 159 stored ones differed in 14.
- Hashes are lost on a restart. If the browser still has the preview, the backend
  reads it once more. This is not worth a table: nothing about posts is stored.
