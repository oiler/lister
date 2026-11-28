# Code review of the M11 change

Created: 2026-11-28 13:20

An agent ran `/code-review high` on the uncommitted M11 change. Read-only. It ran `go vet` and `go test`, which passed. It found two important bugs, one older bug that collab makes reachable, and five smaller items. Seven are fixed, each with a test that a mutation turns red; one is kept as designed.

## Findings and outcomes

| # | Finding | Outcome |
|---|---|---|
| 1 | A shared person adding to a list the owner just deleted would bring the list back as their own | Fixed: item creates carry `restore` only from the owner's page, and the server restores a missing list only with it |
| 2 | `edit_item` and `rename_list` were marked non-destructive, though they overwrite text with no history | Fixed: both are marked destructive |
| 3 | Older: a text edit to an item removed elsewhere was dropped quietly, which collab makes reachable between people | Fixed: the page reports it as an unsaved change |
| 4 | `edit_item` accepted blank text, a removal in effect | Fixed: blank text is refused |
| 5 | When the owner turns collab off mid-edit, the shared person's page shows a save error until reload | Kept as designed: the edit wasn't saved, and the design says the page shows the existing message |
| 6 | A page loaded before this release would turn collab off when the owner changed another option | Fixed: an options body without `collab` keeps it |
| 7 | `PutItem`'s comment still said shared people only check items | Fixed |
| 8 | The new `DESIGN.md` entry packed details into one item | Fixed: a sublist |
