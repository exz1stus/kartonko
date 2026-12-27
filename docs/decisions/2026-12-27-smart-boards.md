# Smart boards are a stored search

**Why:** A board that a sync fills needs no list of images, and tags or an origin
already say what belongs on it.

**How:** `boards.search` has the fields of a search. The images are looked up
every time, among those that both the owner and the viewer can find.

**Consequences:**

- Images cannot be added, removed or ordered by hand.
- Everybody sees the same images, except for private ones of the owner. The board
  does not share those.
- The number of images depends on who looks, and costs a search for each board in
  a list.
- A search by an uploaded picture cannot be kept, because it is not stored.
