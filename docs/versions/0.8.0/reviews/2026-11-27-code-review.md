# Code review of the M9 change

Created: 2026-11-27 14:20

An agent ran `/code-review high` on the uncommitted M9 change. Read-only. It ran `go vet`, `go test`, the JS tests, and `tsc`, which passed. It found three important bugs and four smaller ones; all seven are fixed.

## Findings and outcomes

| # | Finding | Outcome |
|---|---|---|
| 1 | Sweeping or discarding an empty list could lose what a page still open on it typed next, and the page said the list didn't exist | Fixed: adding an item to a missing list creates it again, and a poll that finds the page's own empty list gone treats it as new. Both have tests that a mutation turns red |
| 2 | The `edited_at` backfill copied `updated_at`, which moves with checks, so an old gift list could show when someone picked a gift | Fixed: the backfill copies `created_at` |
| 3 | After a failed Leave, Escape on the reopened dialog left the list without confirming | Fixed: the dialog's return value is cleared each time it opens |
| 4 | The invites-off footer row didn't lay out as a row, because `.page-foot form` won on specificity | Fixed |
| 5 | The Leave error was overwritten by the next poll within seconds | Fixed: the dialog reopens with the error |
| 6 | A link copied from a new, empty list broke when the owner left and the list was discarded | Fixed: Copy link asks for a title or an item first |
| 7 | The page that turns invites back on was headed "Stop list invites" | Fixed: it's headed "List invites" |

## Follow-up review, 2026-11-27

After the owner asked, during the human test, to move **Copy link** to the bottom left of the share dialog and to add **Stop invite emails** to the index footer, an agent ran `/code-review medium` on that change. It found no bugs and four small items: the new test didn't turn invites back on or rule out other reasons for no invite, the changelog left out the new button, and human test step 5 didn't set up its second owner. All four are fixed.
