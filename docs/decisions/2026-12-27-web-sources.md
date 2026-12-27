# RSS feeds and images by address

**Why:** Feeds are the only thing that most sites share. An own scraper per site
breaks often, and sites like Pinterest and Reddit forbid or limit it.

**How:** `backend/internal/discover/web` reads RSS and Atom as a provider, and
finds the images of a page for the upload page. All requests go through
`backend/internal/fetch`.

**Consequences:**

- Users choose the address, so `fetch` must be the only way out. It checks the IP
  when it connects, after DNS and for every redirect, and refuses private ones.
  It has limits for time and size.
- Pages are read without JavaScript. Images that a page loads later are not found.
- A feed only has its newest posts, so older ones cannot be added.
- The address of a feed can contain a token. If it has a query or a password, its
  origins are only shown to the owner.
- The browser loads previews in the import dialog from the site itself, without
  a referrer.
