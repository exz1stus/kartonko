# All galleries work like Discover

**Why:** A click opened a page in the gallery, added an image on the board page and
showed a preview in Discover. Selected images had two different menus, and Delete
on a board deleted the image itself, for everybody.

**Rules:**

- A left click shows an image large (`PreviewDialog`). Its page is one click further.
- A right click takes the image to where the gallery leads: to the upload in
  Discover, to the board next to it. Other galleries lead nowhere, so they keep the
  menu of the browser.
- Selected images get the same tray (`SelectionTray`): tags, a board, one button.
- The bar on top has what the gallery is about, with its settings in a dialog
  behind the button at its end.
- Delete asks if a gallery shows images for a reason that can be taken away: they
  are on the board, or have the tag. Deleting from the server is always the last
  choice.

**How:** A gallery says with `useRemovals` how images can leave it. The tray, the
Delete key and the hints in the footer read that from the selection of the gallery.

**Consequences:**

- The owner of a board can remove images of others from it, but not delete them.
- On a smart board, removing its tag takes the image off. There is nothing else to
  remove it from.
- `/tags` is a plain list of all tags with their counts, by name or by number of
  images. A row of chips above a gallery hid most tags. A tag opens its gallery
  (`/tags?tag=`), which works like the others.
- Links to a tag lead to that gallery. `/?tag=` still works.
