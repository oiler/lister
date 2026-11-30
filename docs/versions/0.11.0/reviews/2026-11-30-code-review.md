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
