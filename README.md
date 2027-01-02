# Production

Everything runs from `deploy/compose.yml`, with settings from `deploy/.env` (see
`template.env`). Embeddings use the CPU unless `compose.gpu.yml` is added:

```sh
cd deploy
docker compose -f compose.yml -f compose.gpu.yml build
docker compose -f compose.yml -f compose.gpu.yml up -d --wait
```

nginx only listens on this machine. A Cloudflare tunnel passes `kartonko.lol`,
`www.kartonko.lol` and `api.kartonko.lol` to `http://localhost:80`.

## Deploying

`deploy/deploy.sh` builds the images of the current commit on your computer, pushes
them to `ghcr.io/exz1stus/kartonko-*` and starts them on the server, which only
downloads them. `deploy/deploy.sh 1a2b3c4d5e6f` starts an earlier build again. It does
not undo database changes.

Once, on your computer: `gh auth refresh -h github.com -s write:packages`. After the
first push, make the four packages public in their settings on GitHub, so that the
server can download them without a password.

Once, for a new server:

```sh
ssh root@SERVER 'bash -s' < deploy/server-setup.sh
scp deploy/.env root@SERVER:/opt/kartonko/deploy/.env
```

Set `DEPLOY_SERVER=root@ADDRESS` in the `deploy/.env` on your computer. Keep the address
out of git, because the tunnel hides it.
`API_ORIGIN`, `FRONTEND_ORIGIN`, `API_LOCAL` and `TURNSTILE_SITE_KEY` are built into the
frontend from the `deploy/.env` on your computer. On a server with 4 GB of RAM, set
`EMBEDDINGS_MEMORY=2500m` in its `.env`.

Never run the same data on two machines at once: Telegram ends a session that is
used from two addresses.

The Cloudflare tunnel runs on the server as the `cloudflared` service, with its settings
in `/etc/cloudflared`. Do not run the same tunnel anywhere else: Cloudflare would send
some of the visitors there.

The development stack has the same container names and volumes, so starting one
replaces the other, and both work on the same data.

## Only the folder

`compose.folder.yml` runs just what [the folder](#library) needs: the backend,
PostgreSQL and Garage, in about 100 MB of RAM. The same tunnel and data are used:

```sh
cd deploy
docker compose -f compose.folder.yml up -d --build --wait --remove-orphans
```

`--remove-orphans` stops the rest of the other stack, which has port 80. To go back,
start the other stack as usual. In the meantime:

- There is no website, so create the folder password before switching.
- The API stays reachable at `api.kartonko.lol`, and syncs from Discover go on.
- New images are not found by what they show until the other stack has embedded them.
- Similar images are only recognised by their perceptual hash, so fewer of them wait
  in the inbox. Identical files are still found.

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

The embedding API can be switched off (`docker compose stop embeddings qdrant`).
Embedding jobs then wait, and the worker does all of them when it is back. Names, tags
and filters still work, `semantic:` and similar images are refused, and duplicates are
only found by their perceptual hash. The reasons are in
`docs/decisions/2027-01-02-embeddings-offline.md`.

Both Compose files run the embedding API and Qdrant. For an embedding API outside the Compose network, set `EMBEDDINGS_URL` to its base URL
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

## Image formats

JPEG, PNG and GIF are stored as they are. The backend converts the others, going
by the content of the file and not by its name:

| Format | Becomes |
|---|---|
| WebP, AVIF, HEIC, JPEG XL | JPEG, or PNG if transparent |
| Animated WebP and AVIF | GIF |
| BMP, TIFF, ICO, PSD | PNG |

The reasons are in `docs/decisions/2026-12-23-image-conversion.md`.

## Duplicates

A new image is compared with the uploaded ones, even if it was recompressed,
cropped, mirrored, captioned or edited. The score is the share of the image that
is unchanged:

| Score | Result |
|---|---|
| 0.999 and above | Rejected as existing. A single dropped image opens the page of the existing one |
| 0.4 to 0.999 | Both images are shown and the user decides |
| below 0.4 | Uploaded |

API clients get status 409 with `duplicates`, and can send the IDs of similar
images that are different as `not_duplicate_of`. `POST /image/duplicates` only
checks. The worker adds the perceptual hashes of older images when it starts.
The reasons are in `docs/decisions/2026-12-23-duplicate-images.md`.

# Library

Kartonko is for sharing, so new images and boards are public. Galleries leave out
your own private and unlisted images. "Show hidden" on your profile adds them, and
so does a search with `visibility:`.

| Visibility | Who sees an image or board |
|---|---|
| `public` | Everyone. The default, which can be changed in the settings |
| `unlisted` | Everyone with the link, which cannot be guessed. Not in the gallery or in searches |
| `private` | Only the owner |

The Telegram bot only finds public images.

**Origins.** An image remembers every post and page it was found at, with the
text and date. Origins from private chats and feeds are only shown to the owner.

**Sync.** A source in Discover can add its new images on its own ("Sync" in
"Construct feed"), with tags, a board, a visibility and filters. It can also add
up to 1000 older images. Deleted images do not come back, from any source.
What it adds from a private chat or to a private board is private by default. All
that people upload or save themselves is public.
Images that look like one that is already there wait in the inbox (`/inbox`).

**From the web.** Drag an image or a link from another website to a gallery, a
board or the upload page, like a file. With Shift it is uploaded right away.
Discover follows RSS and Atom feeds.

**Smart boards** show what matches a search, among everything that is shared.

**Galleries** work the same everywhere: a click opens the page of an image, new
images appear without reloading (not on boards or in ranked searches), and
selected images get tags or go to a board. Delete asks whether to take them off
the board, remove the tag, or delete them from the server.

**As a folder.** All images, your own, boards and tags can be opened in a file
manager. Create a password under "Open as a folder" in the settings, then:

| Where | How |
|---|---|
| Dolphin | Open `webdavs://api.kartonko.lol/dav/` |
| Windows | "Map network drive" with `https://api.kartonko.lol/dav/` |
| macOS | Finder, "Connect to Server" with `https://api.kartonko.lol/dav/` |
| A real path, with rclone | The commands below |

```sh
rclone config create --obscure kartonko webdav url=https://api.kartonko.lol/dav/ vendor=other user=NAME pass=PASSWORD
mkdir -p ~/Kartonko
rclone mount kartonko: ~/Kartonko --vfs-cache-mode full --dir-cache-time 10s
```

On the computer that runs the server, `webdav://localhost:3000/dav/` is much faster,
because the requests do not go through the tunnel.

New images are there when the folder is opened again or refreshed.

| In the folder | In Kartonko |
|---|---|
| Drop an image into `My images`, a board or a tag | Uploads it, and puts it on the board or tags it |
| Copy an image to a board or tag | Puts it on the board, or tags it |
| Rename an image, board or tag | Renames it, for everybody |
| Make a folder in `Boards` or `Tags` | Makes a board or tag |
| Delete an image in a board or tag | Takes it off the board, or removes the tag |
| Save an edited image | Replaces its file |

An image that looks like one that is already there waits in the inbox (`/inbox`).
This needs the same permissions as on the website. Images, boards and tags are only
deleted on the website. The reasons are in `docs/decisions/2026-12-29-folder.md` and
`2026-12-29-folder-writing.md`.

The reasons are in `docs/decisions/2026-12-27-library-visibility.md`,
`2026-12-27-sync.md`, `2026-12-27-web-sources.md`, `2026-12-27-smart-boards.md` and
`2026-12-27-galleries.md`.

# Search

The searchbar takes plain text and `key:value` filters, for example
`prefix:summer_ tag:cat old man, smiling!`. Everything has to match.

| Input | Finds |
|---|---|
| `old man, smiling!` | Images whose name, tags or content match, best match first. Any symbols are allowed |
| `semantic:old_man` | Images that show this, whatever their name and tags; `_` stands for a space |
| `prefix:summer_` | Images whose file name starts with the value |
| `tag:cat` | Images with the tag. Repeat it to require several tags |
| `user:alice` | Images uploaded by the user |
| `board:my-cats` | Images on the board, by its name or address |
| `source:telegram`, `source:"my channel"` | Images from this kind of source (`telegram`, `rss`, `url`), or with this text in the title or address of an origin |
| `visibility:private` | Images that are `private`, `unlisted` or `public` |
| `format:png` | Images of this format: `jpg`, `png` or `gif` |
| `resolution:hd` | Images whose shorter side is at least that long: `hd`, `fhd`, `2k` or `qhd` (1440p), `4k`, `8k`, `1080p`. `2mp` counts megapixels |
| `resolution:1920x1080` | Images of exactly this size. `1920x` and `x1080` check one side |
| `resolution:<hd`, `resolution:>=1920x1080` | Other comparisons: `<`, `<=`, `>`, `>=`, `=` |

After `tag:`, `user:` and `board:` the bar suggests existing values with their number of
images. Once you start typing a `prefix:`, it lists the images that match.

Filters combine with operators:

| Input | Finds |
|---|---|
| `!user:alice`, `!semantic:dog` | Images not uploaded by alice, images that do not clearly show a dog |
| `tag:cat\|dog` | Either tag |
| `tag:cat&dog`, `tag:cat,dog` | Both tags. The comma only works for tags |
| `tag:(cat\|dog)&!sad` | A cat or a dog, but not sad |
| `(tag:cat \| user:bob) !prefix:pin_` | Operators work across keys |

A key applies to all values up to the next key, so `!tag:cat|dog` leaves out
both. `&` binds tighter than `|`, and separate filters all have to match. In
plain text these symbols mean nothing special.

Drop an image on the searchbar, from the gallery or as a file, to find similar
ones, or use the button on its page (`/?similar=<image ID>`). It combines with text and filters, and the image is not stored.

Quote values with spaces or operators: `semantic:"old man"`. Unknown keys are
plain text.
The API takes the same filters as the `text`, `semantic`, `prefix`, `tags` and
`username` query parameters, and expressions as `filter`.

Plain text allows typos (`pintrest`), unfinished words (`skel`) and other
alphabets (`скелет` finds `skeleton`). An exact name comes first, followed by
matching names and tags merged with images that look like the description. Rare
words count more than ones that most names share. The rules are in
`backend/internal/ranking`; names and tags are looked up with the Postgres
`pg_trgm` extension, which the backend enables on start.
