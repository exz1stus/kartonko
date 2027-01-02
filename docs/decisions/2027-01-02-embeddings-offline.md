# Kartonko works without the embeddings

**Why:** a small server without a GPU needs about 20 seconds per image, and every
upload waited for it. So the embedding API can be switched off and on at any time.

- Offline means that no connection can be made. A request that takes too long or
  breaks off still counts as a failed attempt, because one bad image could cause it
  and would block the queue for good.
- After a failed connection, requests fail at once for 10 seconds, so that uploads do
  not wait for a service that is not there.
- The worker leaves a job as it was while the embeddings are offline. Attempts and
  their growing delays would make images wait after it is back.
- Removing the embedding of a deleted image is a job too (`remove_embedding`).
  Before, deleting failed halfway and left the file behind.

**Consequences:** the worker has to run for deletions too. Searches by content fail
with status 503 instead of showing results by name, which would look like matches.
