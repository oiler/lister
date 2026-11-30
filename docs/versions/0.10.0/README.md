# v0.10.0: collab mode

Created: 2026-11-28 12:32
Last modified: 2026-11-30 09:00

Milestone M11. A per-list option lets the people a list is shared with add, edit, and remove items, for a shared grocery list. Agents follow the same permission, and gain tools to edit an item and rename a list.

Rulings: D91 (shared people check items off), D111 (agent tools), D114 (live updates move to the backlog), D115 (collab lets shared people add, edit, and remove), D116 (agents get `edit_item` and `rename_list`).

## This folder

| Path | What it is |
|---|---|
| `README.md` | This record |
| `reviews/2026-11-28-code-review.md` | The agent review of this release's change, and what changed because of it |

## What the release changes

| Path | What it is |
|---|---|
| `internal/store/` | A tenth migration: `lists.collab` |
| `internal/lists/` | The `Collab` option, and the access checks that let shared people change items when it's on |
| `internal/agent/` | `add_items` for shared people on collab lists, and the new `edit_item` and `rename_list` tools |
| `internal/web/templates/`, `static/` | The option in the list's options, and the shared person's page when collab is on |
| `internal/web/static/js/sync.js`, `test/js/sync.test.js` | Only the owner's page asks to restore a missing list, and a text edit to a removed item is reported |
| `internal/web/api.go` | An options body without `collab`, from a page loaded before this release, keeps it as is |
| `ARCHITECTURE.md`, `DESIGN.md`, `ROADMAP.md`, `BACKLOG.md` | The permission, the option, and live updates moved to the backlog |

## Design

### The option

- **Name:** "Let people I share with add, edit, and remove items", under "When this list is shared" in the list's options. Off by default, so D91 still holds for every existing list.
- Only the owner changes it, like the other options. Shared people learn whether it's on, so their page can offer editing.
- It sits apart from the check options: a list can let shared people edit and still hide their checks from the owner.

### What shared people can do with it on

- Add items, edit any item's text, and remove items, through the same API routes the owner uses.
- Not rename or delete the list, share it, change its options, or export it. Those stay owner-only.
- An item a shared person adds counts against the owner's limits: 1,000 items in the list and 10,000 across the owner's lists. Today that count uses the caller, which is right only while the owner is the only one adding.
- Their edits move "Edited" in the dates line, as the owner's do.
- If the owner deletes the list while a shared person is adding an item, the add is refused and the page says the list is gone. Only the owner's page asks the server to restore a missing list (v0.8.0), with a new `restore` field on item creates, so a shared person can't take over the ID of a list its owner deleted.
- A text edit to an item someone else just removed is refused, and the page shows "Some changes weren't saved." Before collab, only the owner's own devices could remove items, so such an edit was dropped quietly.
- An options body without `collab`, from a page loaded before this release, keeps collab as it is, so changing another option there doesn't turn collab off.

### When the owner turns it off

- The shared person's next check, within 3 seconds, shows the page read-only again.
- A change they sent in between is refused with 403. The page shows its existing "Some changes weren't saved. Reload to see the latest." and the next check restores the server's copy.

### The shared person's page

- With collab on, the page looks like the owner's for items: the add row, editable item text, and the remove button. The title stays read-only, and **Share** and **Options** stay hidden.
- The line under the title says "Shared by <owner>. You can add, edit, and check items." With collab off it keeps "You can check items off."

### Agents

- `add_items` works for a shared person on a collab list.
- **`edit_item`** (new): changes one item's text. The owner, or a shared person on a collab list. Blank text is refused, because a blank item is a removal in effect.
- **`rename_list`** (new): changes a list's title. Owner only.
- Both are marked destructive for MCP clients, because they overwrite text and lister keeps no history, so a client that asks before such calls asks.
- `get_list` gains `canEdit`, true for the owner and for a shared person on a collab list, so an agent knows before it tries.
- Still no tool removes items, deletes lists, or shares (D111, D116). Removing an item can't be undone.
- The server's instructions and the tool descriptions say what a shared person can do on a collab list.

### Live updates

Moved to the backlog (D114). Open lists already check for changes every 3 seconds and when the tab returns (D93), so live updates would save about 1.5 seconds on average, at the cost of long-lived connections and a second sync path.

## Human test

1. As the owner, open a list shared with a second address. In **Options**, turn on "Let people I share with add, edit, and remove items".
2. As the shared person, open the list. The line under the title says you can add, edit, and check items. Add "coffee", change an item's text, and remove an item. The title can't be edited, and there's no **Share** or **Options**.
3. As the owner, wait a few seconds: the three changes appear, and the dates line says it was just edited.
4. As the owner, turn the option off. As the shared person, within a few seconds the page is read-only again, and the line says you can check items off.
5. With the option back on, ask Claude, connected as the shared person: "Add tea to <list>." It works. Ask it to rename the list: it says only the owner can.
6. As the owner, ask Claude: "Rename <list> to Weekly groceries, and change coffee to decaf coffee." Both changes show in lister.
7. On a list without the option, as the shared person, ask Claude to add an item. It says only the owner can.

Record each step's result under Results.

## Results

### Human test, 2026-11-30

- **Run by:** the owner, on production.
- **Result:** all 7 steps passed.
- **Found:** nothing.
- **Changed:** nothing.

### Deploy, 2026-11-28

- **Run by:** Claude, with the owner's Fly account.
- **Result:** `fly deploy` built remotely, and machine version 10 passes its health check. `https://li.uselister.com/healthz` answers `ok`, the served `list.js` has the collab option, and the log shows no errors.
- **Found:** nothing.
- **Changed:** nothing.

## Close-out

- [x] Every file in this folder listed under "This folder", and the human test recorded under "Results"
- [x] The version added to `CHANGELOG.md`
- [x] The milestone's row and log entry added to `docs/history.md`
- [x] The milestone removed from `ROADMAP.md`, so the next milestone is first in its list
- Release branch, tag, and next-branch steps don't apply: the project works on `master` and doesn't tag releases yet.
- [x] The branch releases build on pushed to the remote, with the close-out commit
