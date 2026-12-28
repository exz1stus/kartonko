# Kartonko extension

Adds "Save to Kartonko" to the right-click menu of images in Chrome. It uses the
login of kartonko.lol in the same browser.

npm may be missing on the host, so this uses Docker. It needs the whole
repository, because names are cleaned by code of the frontend. From this directory:

```sh
docker run --rm -u "$(id -u):$(id -g)" -e HOME=/tmp -v "$PWD/..:/repo" -w /repo/extension \
  node:24-alpine sh -c 'npm ci && npm run check && npm test && npm run build'
```

To install it, open `chrome://extensions`, turn on "Developer mode", choose
"Load unpacked" and select `.output/chrome-mv3`. After another build, press the
reload button there.

- For previews that link to their original, or name it in a `data-` attribute or
  `srcset`, the original is saved. If the link goes to a page instead of a file,
  open that page and save the image there.
- Click the icon for the account and the settings, which are saved at once.
- While the server cannot be reached or has a problem, the upload limit is reached,
  or nobody is logged in, images wait in the browser. It tries again every minute,
  and when something else is saved. An image that the server fails with 10 times is
  given up.
- On the first save, Chrome asks for access to all sites, because images are often
  on another domain than the page. Without it, only some images can be saved.
- The backend only accepts the ID that comes from `key` in `wxt.config.ts`. After
  changing it, change `extensionOrigin` in `backend/internal/api/middleware.go`.
