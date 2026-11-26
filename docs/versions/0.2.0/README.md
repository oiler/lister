# v0.2.0: lists and items

Created: 2026-11-26 13:20

Milestone M2. A signed-in user creates lists, adds items, and checks them off. Every edit saves without a save action and reaches the user's other devices within seconds. The owner can also rename and delete a list.

## What the release changes

| Path | What it is |
|---|---|
| `internal/store/` | A second migration that adds lists and items |
| `internal/lists/` | List and item rules: ownership, limits, and versions |
| `internal/web/api.go` | The JSON API |
| `internal/web/static/` | The browser app: plain JavaScript modules and CSS |
| `internal/web/templates/` | The index and list page shells |
| `package.json`, `jsconfig.json` | TypeScript 6.0.3, pinned, used only to type-check the JavaScript |
| `test/js/` | `node --test` tests for the sync rules |

## Design

### Data

- **lists:** `id` (a UUID the browser makes), `owner_id`, `name` (optional, up to 200 characters), `version`, `created_at`, `updated_at`.
- **items:** `id` (a UUID the browser makes), `list_id`, `text` (up to 1,000 characters), `checked`, `position`, `created_at`, `updated_at`.
- Each change to a list or its items increases the list's `version`.
- Limits: 1,000 items per list and 500 lists per user.

### API

Every endpoint needs a session and acts only on lists the user owns. Another user's list returns 404, the same as a list that doesn't exist.

| Method and path | What it does |
|---|---|
| `GET /api/lists` | The user's lists, newest first, with item counts |
| `PUT /api/lists/{id}` | Renames the list. With `"create": true`, also creates it if it doesn't exist |
| `DELETE /api/lists/{id}` | Deletes the list and its items |
| `GET /api/lists/{id}` | The list and its items, with `version` as an ETag |
| `PUT /api/lists/{id}/items/{itemId}` | Changes the item's text or checked state. With `"create": true`, also creates it if it doesn't exist |
| `DELETE /api/lists/{id}/items/{itemId}` | Deletes the item |

- The browser makes the IDs, so retrying a `PUT` after a network error can't create a duplicate.
- Only adding an item or starting a list sends `"create": true`. An edit to an item or list that another device deleted gets 404, so it can't bring the item back.
- Writes need `Content-Type: application/json`. Go's `http.CrossOriginProtection` already rejects cross-origin writes.
- Unknown JSON fields and bodies over 16 KB are rejected. A 1,000-character item can take up to 4 KB in JSON.
- The MCP server in M5 uses this same API.

### Saving and sync

- **Edits show at once.** The browser changes the page first, then sends the change.
- **Text saves after a pause.** Typing in an item waits 400 ms after the last keystroke, then sends one `PUT`. A checkbox, add, or delete sends right away.
- **One request at a time per item, in order.** The browser queues changes per item, so an older change can't land after a newer one.
- **Failed saves retry.** The browser retries with one backoff timer, up to 30 seconds apart, and right away when it comes back online. It shows "Not saved yet" until the change lands. Changes waiting in the queue are lost if the tab closes while offline; offline use is in the backlog.
- **A 404 on a delete or an edit isn't an error.** A `DELETE` that gets 404 already landed, and an edit that gets 404 was to something another device deleted. A create that gets 404, and any other rejection, shows "Some changes weren't saved".
- **Leaving waits for saves.** The back arrow waits up to 3 seconds for queued changes to land. A closing tab sends what's left at once, one request per item, and skips items whose list the server hasn't confirmed yet. Closing a brand-new list in its first second can lose its first item.
- **Other devices catch up by polling.** While a list is open and the tab is visible, the browser asks for the list every 3 seconds, and again when the tab regains focus. `If-None-Match` carries the version of the last copy merged, not the version of this device's last write, so a change from another device between two of this device's writes still arrives. An unchanged list returns 304 with no body.
- **Local edits win while they're pending.** When a poll returns, the browser applies the server's copy, except for fields with a change still waiting to send. A focused field takes remote changes too, unless it has its own unsent edit.
- **Nothing edits before the list loads,** so typing on a slow connection can't overwrite the list.
- **Conflicts:** the last write to reach the server wins, per field.

### Pages

- `/` lists the user's lists. The server renders it, so it needs no JavaScript. **New list** goes to `/lists/new`, which redirects to a fresh ID.
- `/lists/{id}` shows the title, the items in the order they were added, and an add-item row. Checked items stay in place, with faded, struck-through text. The list is saved when it gets a title or its first item, so an untouched **New list** leaves nothing behind.
- The server sends a page shell, and the JavaScript loads the data from the API.
- A web app manifest lets a phone add lister to its home screen. A service worker waits for offline use.

### Testing

- Go tests cover the API: ownership, validation, limits, versions, and the ETag.
- `node --test` covers the browser's sync rules: the per-item queue, the pause before saving text, and merging a poll while changes are pending. These need no browser.
- `npx tsc` type-checks the JavaScript.

## Human test

1. Sign in on a phone and on a computer.
2. On the computer, select **New list**, give it a title, and add three items. Each item appears as you press Enter, focus stays in the add row, and the status shows "Saved".
3. On the phone, open the index. The list appears with three unchecked items. Open it.
4. Check an item on the phone. Within a few seconds, the computer shows it checked, in the same place.
5. Edit an item's text on the computer. Within a few seconds, the phone shows the new text.
6. Turn on airplane mode on the phone, check another item, and wait. The status shows "Not saved yet". Turn airplane mode off. The status changes to "Saved", and the computer catches up.
7. Delete an item, rename the list, and reload. Both changes are still there.
8. Delete the list. It disappears from the index on both devices.
9. Select **New list**, then go back without typing. No empty list appears in the index.
10. On an Android phone, add an item with the keyboard's Enter key, then clear an item's text and press Backspace once more. Enter adds the item, and Backspace deletes the empty item. If either fails, note the keyboard app.

Record the result under "Results".

## Results

### Human test, 2026-11-26

- **Run by:** oiler
- **Result:** steps 1 to 9 pass. The owner ran them in Chrome and Safari on one Mac, using Chrome's offline mode in place of airplane mode. Step 10 needs an Android phone and is still open, because the Mac's firewall blocks the phone.
- **Found:** the owner prefers checked items to stay where they are, instead of moving to the "Checked" section.
- **Changed:** checked items now stay in place by default. A setting to move them to the end is in `BACKLOG.md`.

### Machine-led tests, 2026-11-26

- **Run by:** Claude
- **Result:** pass. `go vet`, `go test`, 25 `node --test` sync tests, and `tsc` are clean. 45 mutations turned their named test red, and the two that survived were shown harmless.
- **Found:** an agent review over five rounds found two high-severity sync bugs and several medium ones, all fixed before the commit.
- **Changed:** the fixes are in `8c7d637` and `3d13c5f`.

## Close-out

- [x] Every file in this folder listed under "This folder", and the human test recorded under "Results"
- [x] The version added to `CHANGELOG.md`
- [x] The milestone's row and log entry added to `docs/history.md`
- [x] The milestone removed from `ROADMAP.md`, so the next milestone is first in its list
- Release branch, tag, and next-branch steps don't apply: the project works on `master` and doesn't tag releases yet.
- Open: human test step 10, the Android keyboard check, waits for a phone that can reach the dev server.
