# v0.12.0: insert and reorder items

Created: 2026-11-30 11:01

Milestone M13. Enter on an item adds the next item below it, and items move by dragging a grip or with Alt+↑ and Alt+↓. A move syncs like a text edit.

Rulings: D104 (milestone order). No new rulings.

## This folder

| Path | What it is |
|---|---|
| `README.md` | This record |
| `reviews/2026-11-30-code-review.md` | The agent review of this release's change, and what changed because of it |

## What the release changes

| Path | What it is |
|---|---|
| `internal/lists/` | `ItemPatch.Before`: place a new item, or move an existing one, before another item or at the end |
| `internal/web/static/js/sync.js` | `insertItem` and `moveItem`, with local positions that match the server's, and merges that keep a waiting move |
| `internal/web/static/js/list.js`, `app.css` | Enter splits or adds below, the grip and its drag, and Alt+↑ and Alt+↓ |
| `ARCHITECTURE.md`, `DESIGN.md` | Item order, the grip, and Enter on an item |

## Design

### Where an item goes

Items already sort by a real-number `position`. A move names a neighbor instead of a number, so two devices that move items at once can't collide on a number, and the server can renumber without breaking anyone's waiting move.

- **The field:** `PUT /api/lists/{list}/items/{item}` accepts `"before": "<item id>"`, or `"before": ""` for the end of the list. It goes with `text`, `checked`, and `create` in one request, or alone.
- **The position:** halfway between the anchor and the item just before it, leaving out the item being moved. At the top, the anchor's position minus 1. At the end, the last position plus 1.
- **Running out of room:** when halving can't make a number strictly between the two neighbors, the list renumbers its items 1, 2, 3, and so on in their current order, then places the item. Polls bring the new numbers to every device.
- **An anchor that's gone:** another device can delete it first. A new item then goes at the end, and a move leaves the item where it is. Neither is an error, so a text edit sent in the same request isn't lost.
- **Before itself:** a no-op.
- **Who can:** moving is an item edit, so the owner, and shared people on a collab list (D115). It moves the list's **Edited** date and its version, like a text edit.
- **The browser computes the same position** for an instant display. While any move waits to send, polls keep every item's local position, because a move may have renumbered them all; the server's order arrives once the moves land.

### Order with checked items last

With **Move checked items to the end** on, unchecked and checked items sort as two groups. Moves stay inside the item's group.

- The browser anchors on the next item in the same group, or `""` for the group's end. Either keeps the item exactly where it was dropped within its group.
- A drag can't cross into the other group, and Alt+↑ at the top of a group, or Alt+↓ at its end, does nothing.

### Enter on an item

- **At the end of the text:** adds an empty item below it and moves the cursor there.
- **In the middle of the text:** splits it. The text after the cursor becomes a new item below, with the cursor at its start.
- **At the very start of the text:** adds an empty item above, and the cursor stays put, as in a text editor.
- **A new item takes the check** of the item Enter was pressed on, so the halves of a checked item stay checked, and with checked items last a new item stays beside its neighbor.
- **On an empty item:** removes it and moves to the add row, so pressing Enter twice ends a run of new items, as in Google Docs.
- **An empty item made by Enter:** removed when focus leaves it for another part of the page, or the page closes, while it's still empty, so a stray Enter doesn't leave a blank row behind. Switching apps or tabs doesn't count as leaving.
- A shared person without collab can't edit text, so Enter does nothing for them, as today.
- The add row doesn't change: Enter there adds the item at the end and stays in the add row.

### Dragging

- **The grip:** a ⋮⋮ handle at the start of each row, before the checkbox, shown to people who can edit items. On a phone it's always visible; with a mouse, it shows on hover and focus, like the delete button. The row is 48 px tall, and the grip's tap area is 2rem wide by the row's height.
- **Pointer events,** so touch, pen, and mouse work the same. The grip sets `touch-action: none`, so dragging it doesn't scroll the page; the rest of the row still scrolls.
- **While dragging:** the row follows the pointer, lifted with the level 1 shadow on the raised color, and other rows move out of its way as the pointer passes their middle. Near the top or bottom of the window, the page scrolls.
- **On release:** the item takes its new place, anchored on the row below it in its group, and the move is sent. Escape or a cancelled pointer puts the row back.
- **Polls during a drag** update text and checks but don't reorder rows until the drag ends.
- **Motion:** no animation beyond the 150 ms limit, and none with `prefers-reduced-motion`.

### Keyboard

- **Alt+↑ and Alt+↓** in an item's text move it one place up or down, keeping the cursor where it was. On a Mac, that's Option+↑ and Option+↓.
- **Announced:** a polite live region says "Moved to 3 of 10" after each keyboard or drag move, for screen readers.
- The grip isn't a tab stop: the item's text already takes the keys, and a tab stop per row would double the tabbing through a list.

### Agents

No change. Agents still add items at the end and don't move them. Moving by agent can come later if it's missed.

## Human test

1. On a phone, open one of your lists with at least five items. Tap into the second item, put the cursor at the end, and press Enter. An empty item appears below it with the cursor in it. Type "new one" and wait for **Saved**.
2. Put the cursor in the middle of an item's text and press Enter. The item splits in two, and the cursor is at the start of the second half.
3. Press Enter at the end of an item, then Enter again on the empty item. The empty item is gone and the cursor is in the add row. Press Enter on another item, then tap elsewhere: no empty item stays.
4. Drag an item by its grip from the bottom to the top. The page doesn't scroll while you drag, except near the edge, and the item stays where you drop it.
5. On a desktop with the same list open, within a few seconds the new items and the new order appear.
6. On the desktop, put the cursor in an item and press Option+↑ (Alt+↑ on Windows) three times, then Option+↓ once. The item moves, and the cursor stays in it.
7. Turn on **Move checked items to the end** and check two items. Drag an unchecked item: it can't go below the checked ones. Drag a checked item within the checked group: it stays where you drop it.
8. Share the list with collab on. As the shared person, drag an item; the owner sees the move. Turn collab off: the shared person has no grips, and Enter does nothing in an item.
9. Reload each page. The order is the same as before the reload.

Record each step's result under Results.

## Results

### Human test, 2026-12-01

- **Run by:** the owner, on production, on a phone.
- **Result:** pass. The owner used inserting and reordering on a real grocery trip, with v0.12.1 in place, and reported it works well. The numbered steps weren't recorded one by one.
- **Found:** on a phone, touching the grip started a drag at once, so trying to scroll moved items by accident.
- **Changed:** v0.12.1 makes a finger hold the grip for 300 ms before dragging. See `docs/versions/0.12.1/`.

### Deploy, 2026-11-30

- **Run by:** Claude, with the owner's Fly account.
- **Result:** `fly deploy` built remotely, and machine version 15 passes its health check. `https://li.uselister.com/healthz` answers `ok`, and the served `list.js` and `sync.js` have the drag, Enter, and move code. The log's only errors are the health check failing while the machine started, before it passed.
- **Found:** nothing.
- **Changed:** nothing.

## Close-out

- [x] Every file in this folder listed under "This folder", and the human test recorded under "Results"
- [x] The version added to `CHANGELOG.md`, with v0.12.1
- [x] The milestone's row and log entry added to `docs/history.md`
- [x] The milestone removed from `ROADMAP.md`, so the next milestone is first in its list. M13 was the last one planned.
- Release branch, tag, and next-branch steps don't apply: the project works on `master` and doesn't tag releases yet.
- [x] The branch releases build on pushed to the remote, with the close-out commit
