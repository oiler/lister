# Code review of the M14 change

Created: 2026-12-01 10:05

An agent ran `/code-review high` on the uncommitted M14 change. Read-only. It found five important issues and four nits. Seven are fixed before the commit, each with a test that failed without its fix where the fix is in Go or `sync.js`; two nits are kept as designed. The page flows (delete checked, Undo, ×, Trash, Restore, Copy as Markdown, the Checked heading) were checked in Chrome against a dev server before and after the fixes.

## Findings and outcomes

| # | Finding | Outcome |
|---|---|---|
| 1 | Trashed items don't count against any limit, so deleting and adding again could store far more rows than `MaxItemsPerUser` | Fixed: an owner's trash holds at most 10,000 items; past that the oldest go for good |
| 2 | A create for an item someone else had trashed got `404`, which the browser reads as the list being gone, dropping every queued edit | Fixed: such a create succeeds and changes nothing |
| 3 | A closing page sent delete-checked alongside the create and check it depends on, in any order, so a deleted item could come back | Fixed: items with an unsent create are left out, and items with another unsent edit go as their own `DELETE` |
| 4 | New items at the end, and renumbering, ignored trashed items, so a restore could land after newer items | Fixed: trashed items keep their places; the end and renumbering include them |
| 5 | Restore past the item limit showed success in the Trash dialog and left the page in its error state | Fixed: the dialog restores with its own request and says when the list is full; a refused Undo says so in the bar and the page keeps saving |
| 6 | An item of only spaces went to the trash but got no Undo | Fixed: the server deletes such items for good, by the page's rule |
| 7 | An untitled list whose items were all deleted stays in the index until its trash empties | Kept: discarding it would lose restorable items. Recorded in the release README |
| 8 | "Deleted N items" counts the page's checked items, not the server's | Kept: a skipped item reappears at the next poll; rare and visible. Recorded in the release README |
| 9 | The larger body limit matched any path ending in `/delete-checked` or `/trash/restore` | Fixed: it matches the two routes exactly |
