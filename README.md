# Image processing

Uploads save image metadata and an embedding job together in PostgreSQL. The
`worker` service reads the stored image and builds its search embedding after
the upload responds. Run the worker alongside the backend using the Compose
configuration in `deploy/`. Jobs retry transient errors up to five times;
`embedding_status` on image responses is `pending`, `ready`, or `failed`.

The development Compose file runs the embedding API on an NVIDIA GPU, which
needs `nvidia-container-toolkit`. Without it, add the CPU override:

```sh
cd deploy
docker compose -f compose.dev.yml -f compose.cpu.yml up -d
```

The development Compose file runs the embedding API and Qdrant. For an
embedding API outside the Compose network, set `EMBEDDINGS_URL` to its base URL
including `/api/v1` for both the backend and worker. The default is
`http://embeddings:${EMBEDDINGS_PORT}/api/v1`.

## Changing the embedding model

Text and images are embedded with EmbeddingGemma 2, which understands English,
Ukrainian, Macedonian and many other languages. The model is downloaded on the
first start (1.5 GB) and needs about 1 GB of GPU memory, or 3.5 GB of RAM on the
CPU. It is set in `embeddings/app/config.py` and used by
`embeddings/app/clients/gemma.py`.

Every model has its own Qdrant collection, so all images have to be embedded
again after a change. Queue them once the new embedding service is running:

```sh
docker exec -i postgresql sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < deploy/reembed.sql
```

# Search

The searchbar takes plain text and `key:value` filters, for example
`prefix:pinterest_ tag:cat old man, smiling!`. Everything has to match.

| Input | Finds |
|---|---|
| `old man, smiling!` | Images similar to the description, best match first. Any symbols are allowed |
| `semantic:old_man` | The same as plain text; `_` stands for a space |
| `prefix:pinterest_` | Images whose file name starts with the value |
| `tag:cat` | Images with the tag. Repeat it to require several tags |
| `user:alice` | Images uploaded by the user |

Quote values with spaces: `semantic:"old man"`. Unknown keys are plain text.
The API takes the same filters as the `text`, `prefix`, `tags` and `username`
query parameters.
