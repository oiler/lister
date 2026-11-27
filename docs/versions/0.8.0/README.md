# v0.8.0: everyday polish

Created: 2026-11-27 14:05
Last modified: 2026-11-27 16:47

Milestone M9. Quick wins from the first family use: copy a list's link, a proper home screen icon on iPhone, leave a shared list, turn invites back on, clear away empty lists, show when a list was created and edited, and match the browser bar to Christmas mode.

Rulings: D104 (milestone order).

## This folder

| Path | What it is |
|---|---|
| `README.md` | This record |
| `reviews/2026-11-27-code-review.md` | The agent review of this release's change, and what changed because of it |

## What the release changes

| Path | What it is |
|---|---|
| `internal/store/` | An eighth migration: `lists.edited_at` |
| `internal/lists/` | `Leave`, `UnblockInvites`, `InvitesBlocked`, `DiscardIfEmpty`, the empty-list sweep, and `createdAt` and `editedAt` on a list |
| `internal/web/` | The leave route, `?empty=1` on list delete, the invite routes, and the icons in the page head |
| `internal/web/templates/`, `static/` | The copy-link button, the leave button and dialog, the dates line, the invites note, the theme color, and the PNG icons |
| `internal/web/static/js/dates.js`, `test/js/dates.test.js` | The text of the dates line |
| `DESIGN.md` | The new controls |

## Design

### Copy list link

- The share dialog gains a quiet **Copy link** button at the bottom left, across from **Done**, where the owner asked for it. It copies `https://li.uselister.com/lists/<id>` and says "Link copied." A list that isn't saved yet is saved first, the same way sharing does.
- When the clipboard is refused, the note shows the link as selectable text instead.
- A list with no title and no items asks for one first, because leaving it would discard the list and break the link.
- When no invite is sent, the note says "No invite was sent this time, so copy the link and send it yourself."
- Only the owner sees it. A shared person can copy the address bar.

### Home screen icon

- `apple-touch-icon` is a 180 × 180 PNG with square corners, because iOS rounds them itself and shows a transparent corner as black.
- The manifest adds 192 and 512 PNGs with rounded corners for `any`, and a 512 PNG with square corners for `maskable`. The check marks sit inside the maskable safe zone. The SVG icon stays for browser tabs.
- The PNGs are drawn from the SVG's shapes: the accent square and two check-and-line rows in white.

### Leave a shared list

- A shared person's list page shows a quiet **Leave** button in the top bar, where the owner's buttons are. It opens a confirm dialog: "Leave this list? It goes from your lists. The owner can share it with you again." **Leave** removes their share and goes to the index. If that fails, the dialog opens again with the error.
- `POST /api/lists/{list}/leave` removes the caller's own share. The owner gets 403, and a stranger gets 404.
- The owner sees the person gone from the share dialog. Nobody gets an email.

### Turn invites back on

- After **Stop invites**, the stop page offers **Turn invites back on**, which posts the same token to `POST /invites/start`.
- A signed-in person whose address has invites off sees "Invite emails are off for this address." in the index footer, with a quiet **Turn invites on** button that posts to `POST /invites/on`.
- With invites on, the footer has a quiet **Stop invite emails** button that posts to `POST /invites/off`, so a person who no longer has an invite email can still turn them off. The owner asked for it during the human test.

### Empty lists

- An empty list is one with no title, no items, and no shares.
- Leaving a list page with the back arrow, as the owner, discards the list if it's empty and saved. `DELETE /api/lists/{list}?empty=1` deletes the list only if it's still empty; otherwise it answers 409 and changes nothing.
- A page still open on an empty list that was discarded or swept elsewhere doesn't lose what's typed next. When a poll finds the list gone and the page's copy is empty, the page treats it as a new list. And adding an item to a list ID that no longer exists creates the list again for the caller. An ID that belongs to someone else's list still answers 404.
- Loading the index also deletes the owner's empty lists unchanged for an hour. That catches lists left another way, such as closing the tab. It doesn't run on leaving the page some other way, because iOS can fire `pagehide` when a tab goes to the background, and the list would vanish under the person.

### Created and edited

- Below the items, a muted line reads "Created Nov 27 · Edited today at 3:40 PM". Dates from another year include the year.
- "Edited" means the title or an item's text changed, or an item was added or removed. Checking an item doesn't count. A new `lists.edited_at` holds it. For existing lists it starts at `created_at`, not `updated_at`, because `updated_at` also moved with checks; they show only their creation date until the next edit. Otherwise, on a gift list that hides shared people's checks, the owner would see "Edited 2 minutes ago" when a family member picked something.
- The API's list gains `createdAt` and `editedAt`, in Unix seconds. Shared people see them too.

### Christmas browser bar

- With Christmas mode on, the `theme-color` metas match the Christmas page: `#fbf5ea` in light mode and `#10261b` in dark. The server renders them for first paint, and the page switches them when the option changes.

## Human test

1. As the owner, open a list, select **Share**, then **Copy link**. Paste it into a message: it's the list's address.
2. On an iPhone, open lister in Safari, then **Share**, **Add to Home Screen**. The icon is the blue check list, with no black corners.
3. As a shared person, open a list shared with you. Select **Leave**, then confirm. The index no longer shows it. As the owner, the share dialog no longer lists that person.
4. If a test invite email is at hand, open its stop link and select **Stop invites**, then **Turn invites back on**. Otherwise skip to step 5.
5. Sign in as a spare address and select **Stop invite emails** in the index footer. The footer says invite emails are off. As owner A, share a list with the spare address: no invite arrives. As the spare address, select **Turn invites on**. As a different owner B, share a list with the spare address: the invite arrives. A second share from A wouldn't send one, because an owner invites an address at most once a day.
6. Select **New list**, type an item, delete it, and select the back arrow. The index shows no "Untitled" row.
7. Open a list and edit an item. The line below the list says "Edited today at" the current time. Check an item as a shared person; the owner's line doesn't change.
8. On a phone, open a list in Christmas mode. The browser bar matches the cream page, or the deep green in dark mode. Turn Christmas mode off; the bar goes back.

Record the result under "Results".

## Results

### Human test, 2026-11-27

- **Run by:** oiler, on `https://li.uselister.com`
- **Result:** pass. All 8 steps confirmed.
- **Found:** two requests while testing: move **Copy link** to the bottom left of the share dialog, and a way to stop invites without an invite email, since the test's email was gone.
- **Changed:** both shipped in this release, with steps 4 and 5 rewritten for the footer button, before the steps were finished.

### Machine-led tests, 2026-11-27

- **Run by:** Claude
- **Result:** pass. `go vet`, `go test`, 43 `node --test` tests, and `tsc` are clean. The new list and sync guards, and the dates text, were checked with mutations that turned a named test red. The page controls had no browser test before the human test.
- **Found:** the agent review found three important bugs and four smaller ones, and the follow-up review four small items. See `reviews/2026-11-27-code-review.md`.
- **Changed:** all are fixed.

## Close-out

- [x] Every file in this folder listed under "This folder", and the human test recorded under "Results"
- [x] The version added to `CHANGELOG.md`
- [x] The milestone's row and log entry added to `docs/history.md`
- [x] The milestone removed from `ROADMAP.md`, so the next milestone is first in its list
- Release branch, tag, and next-branch steps don't apply: the project works on `master` and doesn't tag releases yet.
