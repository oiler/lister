# Code review of the M13 change

Created: 2026-11-30 11:20

An agent ran `/code-review high` on the uncommitted M13 change. Read-only. It found four important issues and five smaller ones; all nine are fixed before the commit. The sync fixes have tests; the page script fixes are type-checked, and the Enter, Alt+↑, and mouse-drag paths were checked in Chrome before the review.

## Findings and outcomes

| # | Finding | Outcome |
|---|---|---|
| 1 | Enter at the very start of an item emptied it, moved focus away, and the blur cleanup deleted it, losing its check and ID | Fixed: Enter at the start adds an empty item above and keeps the cursor |
| 2 | A drop turned the row's page index into a list index, which a poll during the drag can shift | Fixed: the drop anchors on the row below it in its group |
| 3 | After a move renumbered positions, a poll mixed server and local scales and scrambled the order until the move landed | Fixed: while any move waits to send, polls keep every local position |
| 4 | Dragging past the focused empty item on a phone blurred it, and the cleanup deleted it | Fixed: rows moved by a drag don't count as leaving |
| 5 | Switching apps deleted an empty item made by Enter | Fixed: blur while the page isn't focused is ignored |
| 6 | Closing the tab saved an empty item made by Enter | Fixed: the page deletes it before sending what's left |
| 7 | With checked items last, Enter on a checked item put the new item far up the list | Fixed: a new item takes the check of the item it came from |
| 8 | `PutItem`'s comment still said new items go at the end | Fixed |
| 9 | A local `fresh` in `render` shadowed the module's `fresh` set | Fixed: renamed `created` |
