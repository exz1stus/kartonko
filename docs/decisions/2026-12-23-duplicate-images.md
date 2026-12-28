# Finding duplicate images by aligning them

**Why:** The same picture is uploaded again after it was recompressed, cropped,
captioned or edited. A SHA-256 only finds identical files, a perceptual hash
misses every crop and mirrored copy, and embeddings also find different pictures
of the same subject.

**How:** Embeddings, the perceptual hash and the newest images that are not
embedded yet give up to 20 candidates. `embeddings/app/services/comparison.py`
then lines each one up with the new image by SIFT features and measures how much
of the area is unchanged.

**Limits:** `DuplicateScore` (0.999, reject) and `SimilarScore` (0.4, ask) in
`backend/internal/image/duplicates.go` were measured on 999 stored images, mostly
memes:

- Recompressed, resized, gray, mirrored and slightly rotated copies scored above
  0.9. So did crops that keep 80% of the image, with few exceptions.
- Captions, stickers and crops to a quarter scored 0.6 to 0.9.
- With a third of the image painted over, about half of the copies were missed.
- The 400 most similar stored pairs only matched if they had the same source.
  60 random pairs all scored 0.
- `DuplicateScore` was 0.9 at first, which rejected copies that the user wanted to
  decide about. Of 60 images, 0.999 still rejects 33 copies saved as JPEG at
  quality 85, 2 mirrored ones and none with 1% painted over. The score ignores
  color and small crops, so 54 gray copies and all that keep 90% of each side
  are still rejected.

**Consequences:**

- The same meme template with another caption is asked about, not rejected.
- Uploads go on while the embedding service is down. Close perceptual hashes are
  then asked about, and nothing but an identical file is rejected.
- A single image is compared when it is queued and again when it is uploaded,
  because copies may arrive in between. Several at once are only compared during
  the upload, because comparing is slow. Questions about similar images come
  after all the others are uploaded, so nothing waits for an answer. Identical
  files are always found by their hash when they are queued. Most of the time
  goes into the features of the stored images, so the embedding service keeps
  those of the last 300 in memory. The backend sends hashes first and only the
  files that are missing after that.

**Later:** Private images of others are left out since `2026-12-27-library-visibility.md`.
