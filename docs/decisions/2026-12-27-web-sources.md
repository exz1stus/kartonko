# RSS feeds and images by address

**Why:** Feeds are the only thing that most sites share. An own scraper per site
breaks often, and sites like Pinterest and Reddit forbid or limit it.

**How:** `backend/internal/discover/web` reads RSS and Atom as a provider, and
finds the images of a page. An image or link that is dragged from another site is
treated like a dropped file (`frontend/lib/image/droppedLink.ts`). There is no form
for addresses: dragging is quicker, and one more button is one more thing to
learn. All requests go through
`backend/internal/fetch`.

**Consequences:**

- Users choose the address, so `fetch` must be the only way out. It checks the IP
  when it connects, after DNS and for every redirect, and refuses private ones.
  It has limits for time and size.
- Pages are read without JavaScript. Images that a page loads later are not found.
- A feed only has its newest posts, so older ones cannot be added.
- The address of a feed can contain a token. If it has a query or a password, its
  origins are only shown to the owner.
- Browsers cannot read files of other sites, so the backend sends them
  (`/discover/import/file`). The origin is stored after the upload.
- For a link to a page, the image that the page wants to be shown for it is used.
