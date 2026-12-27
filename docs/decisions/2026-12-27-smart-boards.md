# Smart boards are a stored search

**Why:** A board that a sync fills needs no list of images, and tags or an origin
already say what belongs on it.

**How:** `boards.search` has the fields of a search. The images are looked up
every time, in the library of the owner.

**Consequences:**

- Images cannot be added, removed or ordered by hand.
- Others see the images on it that they may see. The board does not share them.
- The number of images depends on who looks, and costs a search for each board in
  a list.
- A search by an uploaded picture cannot be kept, because it is not stored.
