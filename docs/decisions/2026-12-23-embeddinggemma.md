# EmbeddingGemma 2 instead of CLIP

**Why:** CLIP only understood English, and searches are also written in
Ukrainian, Macedonian and other languages. (Commit `50158a1`.)

**Consequences:**

- Cyrillic queries are shifted by the average difference to English. Without
  that they lean towards images that contain Cyrillic text.
- Vectors of different models cannot be compared, so each model has its own
  Qdrant collection. After a change, run `deploy/reembed.sql`.
- It needs about 1 GB of GPU memory, or 3.5 GB of RAM on the CPU.
