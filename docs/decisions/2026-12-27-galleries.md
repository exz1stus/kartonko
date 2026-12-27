# All galleries work like Discover

**Why:** A click opened a page in the gallery, added an image on the board page and
showed a preview in Discover. Selected images had two different menus, and Delete
on a board deleted the image itself, for everybody.

**Rules:**

- A click opens the page of an image. Only in Discover, where there is no page
  yet, it shows the image large (`PreviewDialog`).
- A right click opens the page too. In Discover it adds the image to the
  upload. Shift keeps the menu of the browser.
- Selected images get the same tray (`SelectionTray`): tags, a board, one button.
- The bar on top has what the gallery is about, with its settings in a dialog
  behind the button at its end.
- Delete asks if a gallery shows images for a reason that can be taken away: they
  are on the board, or have the tag. Deleting from the server is always the last
  choice.

- New images appear by themselves. While the user is scrolled down they wait behind
  a button, like in Discover, so that nothing moves.

**How:** `GET /image/events` only says that something changed (`image.Changes`), and
the gallery reads its first page again. So filters and visibility need no second
version for events. It works inside one backend process: with several, the signal
has to go through PostgreSQL. Searches that show the best match first do not update.

A gallery says with `useRemovals` how images can leave it. The tray, the
Delete key and the hints in the footer read that from the selection of the gallery.

**Consequences:**

- The owner of a board can remove images of others from it, but not delete them.
- On a smart board, removing its tag takes the image off. There is nothing else to
  remove it from.
- `/tags` is a plain list of all tags with their counts, by name or by number of
  images. A row of chips above a gallery hid most tags. A tag opens its gallery
  (`/tags?tag=`), which works like the others.
- Links to a tag lead to that gallery. `/?tag=` still works.
