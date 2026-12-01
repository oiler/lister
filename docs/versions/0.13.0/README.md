# v0.13.0: Everyday polish II

Created: 2026-12-01 09:49

Milestone M14. Sign-ins renew with use, deleted items go to a trash with **Undo**, one action deletes every checked item, **Copy as Markdown** sits next to **Export as Markdown**, and checked items moved to the end show under a "Checked" heading.

Rulings: D136 (milestone order), D137 (trash and Undo for items), D140 (no Undo for an empty item), D141 (Trash below the list).

## This folder

| Path | What it is |
|---|---|
| `README.md` | This record |
| `reviews/2026-12-01-code-review.md` | The agent review of this release's change, and what changed because of it |

## What the release changes

| Path | What it is |
|---|---|
| `internal/store/` | `items.deleted_at`, set while an item is in the trash |
| `internal/lists/` | Deleting moves an item to the trash; `DeleteChecked`, `Trash`, `Restore`, and `PurgeTrash`; every other query leaves trashed items out |
| `internal/auth/` | `RenewSession`, which moves a session's expiry forward at most once a day |
| `internal/web/` | The renewal on signed-in page loads and polls, and the new trash routes |
| `cmd/lister/` | An hourly sweep that removes items in the trash for more than 30 days |
| `internal/web/static/js/sync.js` | Deleting checked items and restoring, as queued edits that merge with polls |
| `internal/web/static/js/list.js`, `list.html`, `app.css` | The Undo bar, the list actions row, the Trash dialog, Copy as Markdown, and the Checked heading |
| `ARCHITECTURE.md`, `DESIGN.md` | Sessions, the trash, and the new components |

## Design

### Sessions that renew with use

- **When:** a signed-in `GET` request, a page load or a poll, renews the session when its expiry is more than a day behind 30 days from now. So it writes at most once a day per session, and a session lasts 30 days from its last use.
- **The cookie:** the same response sends the session cookie again with a 30-day `Max-Age`, so the browser keeps it as long as the server does.
- **Not renewed:** static files, the health check, and requests without a valid session. `POST` requests skip it, so **Sign out** and **Delete account** never send a fresh cookie with their response.
- **Sign out everywhere** still deletes every session, renewed or not.

### The trash

- **Storage:** an item in the trash keeps its row, with `deleted_at` set to when it was deleted. It keeps its text, check, who checked it, and position, so a restore puts it back exactly as it was.
- **What goes to the trash:** every delete of an item that has text, from the × button, Backspace, or delete all checked. An item whose text is empty or only spaces is deleted for good, because there's nothing to bring back. The page offers Undo by the same rule.
- **Everything else leaves trashed items out:** the list, the index's counts, export, the agent tools, and the item limits. An edit to a trashed item is `404`, as for a deleted one. A create for an item that's in the trash, such as a retry after someone else deleted it, succeeds and changes nothing, because the browser reads a `404` on a create as the list being gone.
- **Places:** trashed items keep their places among the others. A new item at the end goes after them, and renumbering includes them, so a restore puts an item back between the same neighbors. The browser computes positions from the items it shows; the order matches, and the next poll brings the server's numbers.
- **A cap:** trashed items don't count against the item limits, so an owner's trash holds at most 10,000 items across their lists, and past that the oldest go for good. Without it, deleting and adding again could fill the disk.
- **30 days:** the trash shows, and a restore accepts, only items deleted in the last 30 days. An hourly sweep, and one at start, removes older ones for good.
- **Empty lists:** a list with items in its trash isn't empty, so the index doesn't sweep it and leaving it doesn't discard it. Its trash would otherwise go with it. An untitled list whose items were all deleted therefore stays in the index until its trash empties; losing a restorable item is worse.
- **Who:** the owner, and shared people on a collab list, the same people who delete items. Restoring syncs like any other edit: it moves the list's version and **Edited** date.
- **Limits:** a restore that would take the list past 1,000 items, or the owner past 10,000, restores nothing and returns `409`. The page says the list is full, in the Undo bar or the Trash dialog, and keeps saving other edits.
- **Lists aren't covered:** deleting a list keeps its confirm dialog and is permanent.

### The routes

- `DELETE /api/lists/{list}/items/{item}`: as before, now to the trash.
- `POST /api/lists/{list}/delete-checked` with `{"ids": [...]}`: moves to the trash those of the given items that the caller sees as checked. The browser sends the checked items it shows, so an item someone checked a moment ago on another device isn't deleted unseen. With hidden checks, the caller sees only some checks, so only those go. It returns the version and the IDs it deleted.
- `GET /api/lists/{list}/trash`: the trash, newest first, as `{"items": [{"id", "text", "deletedAt"}]}`.
- `POST /api/lists/{list}/trash/restore` with `{"ids": [...]}`: restores the given items that are in the trash; other IDs are skipped. It returns the version.
- Each request is one write against the per-person write limit, however many items it covers. The two `POST` routes accept bodies up to 1,000 IDs.

### Undo

- **The bar:** after the × button, Backspace on an item with text, or **Delete checked items**, a bar at the bottom says "Deleted "milk"" or "Deleted 4 items", with **Undo**. It goes after 6 seconds, unless the pointer or focus is in it. A new delete replaces it. A hidden live region announces it.
- **Backspace on an empty item** shows no bar, because the empty item is deleted for good. Enter on an empty item, and an empty item made by Enter that focus leaves, also delete for good without a bar. This differs from the roadmap's wording, which lists Backspace, because an empty item can't be told apart from a blank row. The owner accepted this in D140.
- **Undo** puts the items back at once, where they were, and sends a restore. If the delete hasn't been sent yet, it's dropped from the queue instead, so nothing reaches the server.
- **In the queue:** a delete-checked or restore request names every item it covers, so a poll that arrives while it waits neither brings back the deleted items nor drops the restored ones.
- **Closing the page:** a closing page sends what's left at once, in any order. An unsent delete-checked leaves out items whose create never went, and sends an item with another unsent edit as its own `DELETE`, so it can't land before the check it depends on.
- **The count:** "Deleted 4 items" counts what the page showed as checked. If the server skips one, because someone unchecked it a moment before, it comes back at the next poll. The bar isn't corrected; that case is rare and visible.

### Delete checked items and Trash

- **Where:** a row of quiet buttons below the items, for people who can edit items: **Delete checked items**, shown when at least one item shows as checked, and **Trash**.
- The roadmap puts **Trash** in the list's options, but shared people on a collab list can't open the options and also see the trash, so it sits in this row for everyone who can edit items. The owner accepted this in D141.
- **Delete checked items** asks nothing; the Undo bar and the trash cover a mistake.
- **The Trash dialog** lists each item's text and when it was deleted, newest first, with a quiet **Restore** button on each row. A note says items stay for 30 days. An empty trash says "Nothing in the trash."

### Copy as Markdown

- A quiet **Copy as Markdown** button next to **Export as Markdown** in the list's options, owner only, like export. It copies the export's text: the title as a heading, then every item with its check.
- It waits for pending edits, as export does. Safari allows a copy after a fetch only through a `ClipboardItem` given a promise, so it uses that and falls back to `writeText`. The note says "Copied." or why not.

### The Checked heading

- With **Move checked items to the end** on and at least one item showing as checked, the checked items sit in their own list under a small muted "Checked" heading.
- **The add row moves up** to the end of the unchecked items, above the heading, which is where a new item appears. Without the option, or with nothing checked, the page looks as it does today.
- Dragging stays inside each list, as moves already stay inside their group.

## Human test

1. On a phone, sign in, then check the session cookie's expiry in a desktop browser's developer tools after a day of use. It's 30 days from the latest visit, not from signing in. (A day's wait can be skipped by checking the `sessions` row in dev mode.)
2. Delete an item with ×. The Undo bar shows "Deleted "…"". Tap **Undo**: the item is back in its place, with its check.
3. Check three items and tap **Delete checked items**. They go at once, and the bar says "Deleted 3 items". Wait for the bar to go.
4. Open **Trash**. The three items are there, newest first. Restore one: it's back in the list where it was.
5. On a second device with the list open, within a few seconds the deletes and the restore appear.
6. Turn on **Hide what others check from me**, share the list with collab on, and have the shared person check two items. As the owner, check one more and tap **Delete checked items**. Only the owner's item goes. As the shared person, open **Trash**: it shows the owner's deleted items.
7. In the options, tap **Copy as Markdown**, then paste into a note. The title and every item with its check are there.
8. Turn on **Move checked items to the end**. The checked items sit under "Checked", and **Add item** is above the heading. Drag a checked item within the checked list.
9. Clear an item's text and press Backspace: it's gone, with no Undo bar, and it isn't in the trash.

Record each step's result under Results.

## Results

### Human test, 2026-12-01

- **Run by:** the owner, on production.
- **Result:** pass. The owner reported every step passed; the steps weren't recorded one by one.
- **Found:** nothing.
- **Changed:** nothing.

### Machine-led tests, 2026-12-01

- **Run by:** Claude, in the owner's Chrome with Claude in Chrome, on production, on a new list "M14 test (Claude)".
- **Result:** pass. Delete checked items removed the three checked items, with "Deleted 3 items"; Undo put all three back in place and checked. × showed "Deleted "milk"", the Trash dialog listed it with "Deleted today at 10:52 AM", and Restore put it back. With checked items last, the "Checked" heading and its list showed, with Add item above. Backspace on a cleared item deleted it with no bar and nothing in the trash. Copy as Markdown said "Copied."; the clipboard's contents weren't read back, because that needs a permission prompt. The status stayed "Saved" throughout.
- **Found:** nothing.
- **Changed:** nothing.

### Deploy, 2026-12-01

- **Run by:** Claude, with the owner's Fly account.
- **Result:** `fly deploy` built remotely, and machine version 17 passes its health check. `https://li.uselister.com/healthz` answers `ok`, the served `sync.js` has the delete-checked and restore code, and the trash route answers `401` without a session. The log's only errors are the health check failing while the machine started, before it passed.
- **Found:** nothing.
- **Changed:** nothing.

## Close-out

- [x] Every file in this folder listed under "This folder", and the human test recorded under "Results"
- [x] The version added to `CHANGELOG.md`
- [x] The milestone's row and log entry added to `docs/history.md`
- [x] The milestone removed from `ROADMAP.md`, so the next milestone is first in its list
- Release branch, tag, and next-branch steps don't apply: the project works on `master` and doesn't tag releases yet.
- [x] The branch releases build on pushed to the remote, with the close-out commit
