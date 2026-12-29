# The folder can change things, but not delete images

**Why:** Dropping files into a folder is the easiest way to upload and sort them.
`2026-12-29-folder.md` left this out, because deleting a file could mean two things.

**What a change means:**

| In the folder | In Kartonko |
|---|---|
| Save a new file in `My images`, a board or a tag | Upload it, and put it on the board or tag it |
| Save over a file | Replace the file of the image |
| Copy to a board or tag | Put it on the board, or tag it |
| Move from a board or tag to another | The same, and take it off the first one |
| Rename a file, a board or a tag | Rename it, for everybody |
| Make a folder in `Boards` or `Tags` | A new board or tag |
| Delete a file in a board or tag | Take it off the board, or remove the tag |

**Rules:**

- Everything goes through the services of the website, so permissions, duplicates and
  the upload limit are the same. `dav/write.go` checks permissions before it uploads
  or moves, so that nothing is done by half.
- An image is never deleted from the server, and neither is a board or tag. The answer
  is 403. Moving an image out of `All images` or `My images` leaves it there.
- An image never overwrites another one by copying or moving.
- An image that is there already is used, instead of failing. One that only looks like
  another waits in the inbox with its name, board and tag, because a file manager
  cannot show both. Until then the user sees it in the folder as a temporary file.
  Its record in `discover_items` is deleted after the decision, because a folder is no
  origin. At most 200 images can wait, after that saving fails.
- Some programs delete a file and then save the new version. If an image was just taken
  off a board, and one that looks like it is saved under the same name, it is an edit
  of that image and goes back on. Without this, it would wait in the inbox or be lost.
- Only images can be stored. Temporary files are kept in memory for 15 minutes
  (`isTemporary`), because many programs save by writing one and renaming it.

**Consequences:**

- Names are cleaned like on the website (`ranking.SanitizeName`), and files can be
  converted. Clients would think that the upload failed, so `dav/memory.go` remembers
  the name they used, and shortly the size that they sent.
- Locks are given to everybody and do nothing. Windows and macOS need them to write.
- The password can now change things. It is still only for the folder.
