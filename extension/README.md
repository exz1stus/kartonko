# Kartonko extension

Adds "Save to Kartonko" to the right-click menu of images in Chrome. It uses the
login of kartonko.lol in the same browser.

npm may be missing on the host, so this uses Docker. From this directory:

```sh
docker run --rm -u "$(id -u):$(id -g)" -e HOME=/tmp -v "$PWD:/app" -w /app \
  node:24-alpine sh -c 'npm ci && npm run check && npm test && npm run build'
```

To install it, open `chrome://extensions`, turn on "Developer mode", choose
"Load unpacked" and select `.output/chrome-mv3`. After another build, press the
reload button there.

- On the first save, Chrome asks for access to all sites, because images are often
  on another domain than the page. Without it, only some images can be saved.
- The backend only accepts the ID that comes from `key` in `wxt.config.ts`. After
  changing it, change `extensionOrigin` in `backend/internal/api/middleware.go`.
