# Code review of the M12 change

Created: 2026-11-30 11:45

An agent ran `/code-review high` on the uncommitted M12 change. Read-only. It found four important issues and five smaller ones; all nine are fixed, each with a test that a mutation turns red or, for the page script, a type-checked change. Before the review, a browser check found the select bar sat mid-page on a short index; it's now fixed to the bottom of the window.

## Findings and outcomes

| # | Finding | Outcome |
|---|---|---|
| 1 | The bulk route's 16 KB body limit fit about 415 IDs, not the 500 the design promises | Fixed: the bulk route's limit fits 500 IDs and a tag |
| 2 | An open list page kept an old pin state, because pinning doesn't change the version the ETag uses | Fixed: the ETag carries the pin |
| 3 | SQLite's `NOCASE` folds only ASCII, so "été" and "ÉTÉ" were two tags in the database but one on the page, and untagging could miss one | Fixed: `list_tags.tag_key` holds the lowercase tag, and matching uses it |
| 4 | The tag dialog offered only tags on rows shown, not all the person's tags | Fixed: the page carries the person's full tag list |
| 5 | Bulk delete counted a repeated ID twice | Fixed: IDs are deduplicated |
| 6 | A tag filter in another case showed "All tags" in the menu, so changing the sort dropped the filter | Fixed: the view returns the tag in the person's spelling |
| 7 | With every list archived, the index said "No lists yet" | Fixed: it says how many are archived, with a link |
| 8 | Leaving only shared lists, the dialog's button still said Delete | Fixed: it says Leave |
| 9 | A failed change to a mixed tag box left it unchecked instead of mixed | Fixed |

## Follow-up review, 2026-11-30

After the human test, the owner asked to rename **Lists** to **Active** and for a direct way to select a list. That change, `a05acc1`, was committed before its agent review, against the project's rule; the review ran on the commit afterward. `/code-review medium` found four important issues and three smaller ones, all fixed in the next commit:

| # | Finding | Outcome |
|---|---|---|
| 1 | After a long press with no click, the next tap on that row was swallowed | Fixed: the flag clears after the press ends and on the next press |
| 2 | On a desktop, the hover mark vanished as the pointer crossed the gap toward it | Fixed: the row's hover area reaches into the margin; checked in Chrome |
| 3 | In narrow desktop windows, the mark sat off the screen | Fixed: it shows only when the window is at least 46rem wide; Select still works |
| 4 | Android's own long press could win the race and cancel selecting | Fixed: the press is 400 ms, and the browser's long press starts selecting too |
| 5 | Desktop users couldn't select list titles as text | Fixed: that's only turned off on touch screens |
| 6 | A `:focus-visible` rule never matched, because the mark is hidden | Fixed: dropped; keyboard users use **Select** |
| 7 | Without JavaScript, the hover mark showed but did nothing | Fixed: it shows only after the page script adds a class |
