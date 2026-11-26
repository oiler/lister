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
| `PUT /api/lists/{id}` | Creates the list, or renames it |
| `DELETE /api/lists/{id}` | Deletes the list and its items |
| `GET /api/lists/{id}` | The list and its items, with `version` as an ETag |
| `PUT /api/lists/{id}/items/{itemId}` | Creates the item, or changes its text or checked state |
| `DELETE /api/lists/{id}/items/{itemId}` | Deletes the item |

- The browser makes the IDs, so retrying a `PUT` after a network error can't create a duplicate.
- Writes need `Content-Type: application/json`. Go's `http.CrossOriginProtection` already rejects cross-origin writes.
- Unknown JSON fields and bodies over 4 KB are rejected.
- The MCP server in M5 uses this same API.

### Saving and sync

- **Edits show at once.** The browser changes the page first, then sends the change.
- **Text saves after a pause.** Typing in an item waits 400 ms after the last keystroke, then sends one `PUT`. A checkbox, add, or delete sends right away.
- **One request at a time per item, in order.** The browser queues changes per item, so an older change can't land after a newer one.
- **Failed saves retry.** The browser retries with backoff and shows "Not saved yet" until the change lands. Changes waiting in the queue are lost if the tab closes while offline; offline use is in the backlog.
- **Other devices catch up by polling.** While a list is open and the tab is visible, the browser asks for the list every 3 seconds with `If-None-Match`, and again when the tab regains focus. An unchanged list returns 304 with no body.
- **Local edits win while they're pending.** When a poll returns, the browser applies the server's copy, except for fields with a change still waiting to send.
- **Conflicts:** the last write to reach the server wins, per field.

### Pages

- `/` lists the user's lists, and has **New list**, which makes an ID and opens `/lists/{id}`.
- `/lists/{id}` shows the title, the unchecked items, an add-item row, and a "Checked" section. The list is saved when it gets a title or its first item, so an untouched **New list** leaves nothing behind.
- The server sends a page shell, and the JavaScript loads the data from the API.
- A web app manifest lets a phone add lister to its home screen. A service worker waits for offline use.

### Testing

- Go tests cover the API: ownership, validation, limits, versions, and the ETag.
- `node --test` covers the browser's sync rules: the per-item queue, the pause before saving text, and merging a poll while changes are pending. These need no browser.
- `npx tsc` type-checks the JavaScript.

## Human test

1. Sign in on a phone and on a computer.
2. On the computer, select **New list**, give it a title, and add three items. Each item appears as you press Enter, and the status shows "Saved".
3. On the phone, open the index. The list appears with three unchecked items. Open it.
4. Check an item on the phone. Within a few seconds, the computer shows it in the "Checked" section.
5. Edit an item's text on the computer. Within a few seconds, the phone shows the new text.
6. Turn on airplane mode on the phone, check another item, and wait. The status shows "Not saved yet". Turn airplane mode off. The status changes to "Saved", and the computer catches up.
7. Delete an item, rename the list, and reload. Both changes are still there.
8. Delete the list. It disappears from the index on both devices.
9. Select **New list**, then go back without typing. No empty list appears in the index.

Record the result under "Results".

## Results
