# v0.11.0: organizing lists

Created: 2026-11-30 09:39
Last modified: 2026-11-30 15:40

Milestone M12. Tags on lists, archiving, deleting from the index, filtering and sorting the index, actions on several lists at once, and one pinned list at the top.

Rulings: D105 (tags, not folders), D117 (each person's own tags), D118 (archiving affects only your index), D119 (deleting a shared list from the index leaves it), D120 (pinning joins M12).

## This folder

| Path | What it is |
|---|---|
| `README.md` | This record |
| `reviews/2026-11-30-code-review.md` | The agent review of this release's change, and what changed because of it |

## What the release changes

| Path | What it is |
|---|---|
| `internal/store/` | An eleventh migration: `list_marks` for archive and pin, and `list_tags` |
| `internal/lists/` | Each person's tags, archive, and pin on a list; the index's filter and sort; actions on several lists |
| `internal/web/` | The index's query parameters, the archived view, and `POST /api/lists/bulk` |
| `internal/web/templates/`, `static/` | The index's filter bar, tags on rows, select mode with its action bar, the tag dialog, and pin in the list's options |
| `internal/agent/` | `list_lists` shows each list's tags, and whether it's archived or pinned |
| `internal/web/static/js/index.js`, `sync.js`, `list.js` | Select mode, the tag and delete dialogs, and pin in the list's options |
| `ARCHITECTURE.md`, `DESIGN.md`, `ROADMAP.md`, `BACKLOG.md` | The index's organization, and pinning moved from the backlog |

## Design

### Each person's view of a list

Tags, archive, and pin belong to the person, not the list (D117, D118). A shared person organizes their own index, and the owner and others never see it.

- **Data:**
    - `list_marks`: `user_id`, `list_id`, `archived_at`, `pinned`, one row per person and list, created when first needed. At most one pinned row per person, enforced by a unique index on `user_id` where `pinned = 1`.
    - `list_tags`: `user_id`, `list_id`, `tag` in the person's spelling, and `tag_key`, the tag in lowercase in every script, for matching.
    - Both cascade when the list or the account is deleted. Leaving a list, or the owner removing a share, deletes that person's marks and tags on it, so nothing stale stays behind if it's shared again.
- **Access:** every change checks that the person can see the list, through the same `access` check as everything else. A list they can't see is "not found".

### Tags

- A tag is 1 to 30 characters of printable text, trimmed, with no control or format characters. Case is kept as first typed, but matching ignores case in every script, so "Food" and "food" are one tag, and so are "été" and "ÉTÉ".
- A list holds up to 10 of a person's tags, and a person has up to 100 distinct tags.
- A tag exists while at least one of the person's lists has it. Removing it from the last list removes it.
- Rows on the index show their tags as small muted labels after the title.

### Archive

- A list is always visible in some view; only **Delete** removes one. The owner chose the word **Archive** for moving a list out of the main view, as Google Keep and Gmail use it, on 2026-11-30.
- A view switcher at the top of the index has **Active** (everything not archived, the default), **Archived**, and **All**. The owner renamed **Lists** to **Active** after the human test. Tag and search filters apply within the view. In **All**, archived rows carry a muted "Archived" label.
- Archiving moves a list from **Active** to **Archived**. It still opens by link, others still see it, and it still syncs. **Unarchive** moves it back.
- Archiving a pinned list unpins it.
- The empty-list sweep doesn't change: it deletes the owner's empty lists, archived or not.

### Delete from the index

- In select mode, **Delete** deletes your own selected lists and leaves the shared ones (D119).
- The confirm dialog counts both: "Delete 3 lists and leave 1 shared list? You can't undo deleting." With only own lists, it reads "Delete 3 lists? You can't undo it."

### Filter and sort

- A bar above the lists holds a search field that filters by title, a tag menu with your tags, and a sort menu: **Last change** (the default), **Name**, and **Date created**.
- They're a GET form with `q`, `tag`, `sort`, and `view` parameters, rendered on the server, so they work without JavaScript and a filtered view has a link. The page doesn't remember them between visits; that can come later if it's missed.
- Name sort ignores case, with untitled lists last. Last change uses `updated_at`, as today. Date created uses `created_at`, newest first.
- Filters apply to both sections: your lists, and lists shared with you.
- With a filter on and nothing matching, the index says "No lists match." with a link that clears the filters.
- With every list archived, **Active** says where they are: "No lists here. Your 3 archived lists are under Archived."

### Select mode and actions on several lists

- A quiet **Select** button by **Import** and **New list** turns on select mode: each row gains a checkbox, rows stop opening the list, and an action bar appears at the bottom with the count selected and **Archive**, **Tag**, **Pin**, and **Delete**, then **Cancel**, which leaves select mode. Each action also ends select mode. **Archive** reads **Unarchive** when every selected list is archived.
- Two more ways in, added after the human test, because **Select** alone was clunky:
    - On a phone, pressing and holding a row for half a second starts select mode with it chosen, as Google Keep does. Moving the finger cancels it, so scrolling doesn't select.
    - On a desktop, a round mark shows in the left margin when a row is hovered; clicking it starts select mode with that row chosen.
    - The mark is round, not a square checkbox, so it doesn't look like an item's checkbox inside a list.
- **Pin** is enabled only with exactly one list selected, and pins it (or unpins it if it's pinned). It's how a shared person pins, since only the owner has a list's options.
- **Tag** opens a dialog of your tags, each with a checkbox: checked when every selected list has it, mixed when some do. Checking adds it to all, unchecking removes it from all. A field adds a new tag to all of them.
- The actions post to `POST /api/lists/bulk` with `{"ids": [...], "action": "...", "tag": "..."}`, for up to 500 lists, with a body limit sized to fit them. Repeated IDs count once. Actions are `archive`, `unarchive`, `pin`, `unpin`, `tag`, `untag`, and `delete`. Every list is checked for access first; if any isn't visible, nothing changes and the answer is 404. Bulk actions count as one write against the person's write limit.
- After an action, the page reloads the index.

### Pin

- The pinned list shows first, above both sections, with a pin mark. One per person (D120).
- The owner pins and unpins from the list's options: "Pin to the top of my lists". Pinning another list moves the pin. Shared people pin from select mode.
- The list's ETag carries the pin, because pinning doesn't change the list's version, so an open list page learns about a pin made elsewhere.

### Agents

- `list_lists` gains each list's `tags`, `archived`, and `pinned`, as the person sees them. Archived lists are included, marked, so an agent can still find them.
- No new tools: agents don't tag, archive, pin, or delete in this release.

## Human test

1. On the index, select **Select**, pick two of your lists, and select **Tag**. Add the tag "home". Both rows show "home".
2. Pick one of them and a list shared with you, select **Tag**, and check "home" for the shared one too. The dialog showed "home" as mixed before you checked it.
3. In the filter bar, choose the tag "home": only those three lists show. Type part of one title in the search: only it shows. Clear the filters.
4. Sort by **Name**, then **Date created**: the order changes as expected.
5. Select a list and **Archive** it. It leaves **Active**. Open **Archived**: it's there. Open **All**: it's there with an "Archived" label. In **Archived**, select it and **Unarchive**: it's back in **Active**.
6. As the person the list is shared with, check that the owner's tags and archive didn't change your index.
7. Open one of your lists, open **Options**, and turn on "Pin to the top of my lists". On the index, it's first. As a shared person, pin a shared list from select mode; it's first on their index.
8. Select one of your lists and a shared list, and select **Delete**. The dialog says one list is deleted and one is left. Confirm: both are gone from your index, and the owner still has the shared list.
9. Ask Claude: "What lists do I have tagged home?" It answers from the tags.

Record each step's result under Results.

## Results

### Human test, 2026-11-30

- **Run by:** the owner, on production.
- **Result:** all 9 steps passed.
- **Found:** **Lists** read better as **Active**, and **Select** alone was a clunky way to start selecting.
- **Changed:** the view is named **Active**. A long press on a phone, or the round mark on hover on a desktop, starts select mode with that list chosen. Claude checked the round mark in Chrome on a desktop; the long press needs a check on a phone.

### Phone layout and Cancel, 2026-11-30

- **Run by:** the owner on a phone, and Claude.
- **Result:** the long press works on the owner's phone.
- **Found:** on a phone, the sort menu fell to its own line beside a wide search box, and the select bar's **Done** read wrong before any action.
- **Changed:** on a phone, search takes a full row and the two menus share the next. The select bar's button reads **Cancel**, because every action ends select mode. Both deployed on 2026-11-30.

### Second deploy, 2026-11-30

- **Run by:** Claude, with the owner's Fly account.
- **Result:** machine version 12 passes its health check, and the served files have the **Active** view, the long press, and the hover mark. The log shows no errors.
- **Found:** nothing.
- **Changed:** nothing.

### Deploy, 2026-11-30

- **Run by:** Claude, with the owner's Fly account.
- **Result:** `fly deploy` built remotely, and machine version 11 passes its health check. `https://li.uselister.com/healthz` answers `ok`, the served `index.js` has select mode, and the log shows no errors.
- **Found:** nothing.
- **Changed:** nothing.

## Close-out

- [x] Every file in this folder listed under "This folder", and the human test recorded under "Results"
- [x] The version added to `CHANGELOG.md`
- [x] The milestone's row and log entry added to `docs/history.md`
- [x] The milestone removed from `ROADMAP.md`, so the next milestone is first in its list
- Release branch, tag, and next-branch steps don't apply: the project works on `master` and doesn't tag releases yet.
- [x] The branch releases build on pushed to the remote, with the close-out commit
