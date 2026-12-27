- ~~Fixed Nginx config~~
- CI / CD Pipeline with testing, building on github, container pulling on server
- Crawling from selected resources: telegram groups, discord active channels
- Web universal scraping: each user has its saved sources, he can open them as gallery and view, or site view with upload on click for "<img>" elements

FRONTEND:

- ~~Tags input hints~~
- ~~Upload Form to use grid~~
- ~~Upload image progress bar~~
- Pallete searching
- Virtual DOM for masonry
- ~~Url uploading~~
- Perspective image card over inteface
- Image page
- Dynamic favicon and title
- Reverse image search, find image origins, suggest replacing image with better resolution
- Saucenao
- Rework log loading
- Log grouping
- ~~Single upload if hash matches, route to image page~~
- Profile page
- Single error handling system
- Tags mouse tooltip overlay
- Single filtering system for searching and boards
- Themes
- Bg image
- Image sound
- ~~Image surfing page, add image sources~~
- Image UPDATE method
- Image editing page
- ~~Photopea edit image integration~~
- Uploading update webhook
- ~~Fix captcha not reloading on error upload~~
- Add Last seen on webhooks
- rework profile pop up

BACKEND:

- ~~Delete image query~~
- ~~Rewrite to service/repo~~

- ~~Cover Api with swagger~~
- ~~Generate DTOs from swagger~~
- ~~Generate Orval api methods from swagger~~
- ~~new doc frontend scalar~~
- ~~add boards~~
- ~~rewrite api to valid crud, add update, add frontend way to manipulate~~
- Store user picture
- remake log

- move to rabbit mq events
- fast upload route
- revert upload to json

- From filename to hash identification, optional names
- Api token for frontend and telegram
- Rate limiting
    - No limits for moderator users
- Last seen webhook
- Upload image creates tags that doesn't exist
- ~~DB transactions, prevent upload abort errors~~
- ~~hashing on pHash~~
- ~~comparing for duplicates with CLIP~~
- searching pipeline
- suggest similar images for boards

- crawling
- image proccessing (ocr, embeddings, metadata extraction, categorization)
- searching

TESTS:

- Testing on pre-push
- Backend-Embeddings integration tests
- Backend-Frontend integration tests
- Repo tests
- Services tests
- Auth tests

TGBOT:

- Rewrite tgbot to use webhooks
- Save to kartonko on reaction
- Scan all group for new images and create group board

immich
Hydrus Network
gallery-dl
yt-dlp
