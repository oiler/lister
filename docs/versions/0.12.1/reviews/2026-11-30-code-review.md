# Code review of the v0.12.1 change

Created: 2026-11-30 12:50

An agent ran `/code-review high` on the uncommitted patch. Read-only. It found three important issues and three smaller ones. Five are fixed before the commit; one is left to the human test on real phones, for the reason below.

## Findings and outcomes

| # | Finding | Outcome |
|---|---|---|
| 1 | A quick tap on a grip on Android moved focus, closing the keyboard and committing the add row or deleting an empty item made by Enter | Fixed: pointerdown is prevented for every pointer, which doesn't stop scrolling |
| 2 | A poll during the hold could reorder rows, so the row that lifted wasn't the one under the finger | Fixed: rows don't reorder during a hold; the waiting order applies when the hold ends without a drag |
| 3 | A drift during the hold might let the browser commit to scrolling, so the drag that follows is cancelled | Not changed; human test steps 2 and 3 check it. The suggested fix, preventing touchmove during the hold, would stop real swipes from scrolling in Chrome, which is the bug this patch fixes. Browsers commit to scrolling only past their own touch slop, about 10 to 15 px, and a hold drifting more than 8 px is already cancelled |
| 4 | The phone vibrated even when the drag didn't start | Fixed: it vibrates only when the drag starts |
| 5 | Right-clicking the grip with a mouse no longer opened the context menu | Fixed: the menu is blocked only during a hold or drag |
| 6 | `DESIGN.md` didn't say a pen waits for the hold too | Fixed |
