# v0.12.1: hold to drag on touch screens

Created: 2026-11-30 12:30

A patch to v0.12.0 (M13). In use on a phone, the owner moved items by accident while trying to scroll, because touching the grip started a drag at once. On touch screens, a drag now starts only after holding the grip still.

## This folder

| Path | What it is |
|---|---|
| `README.md` | This record |
| `reviews/2026-11-30-code-review.md` | The agent review of this patch, and what changed because of it |

## What the release changes

| Path | What it is |
|---|---|
| `internal/web/static/js/list.js` | On touch and pen, the grip waits for a hold before dragging; moving first scrolls the page |
| `internal/web/static/app.css` | The grip lets the page scroll until a drag starts |
| `DESIGN.md` | The grip's hold on touch screens |

## Design

- **Hold to drag:** on a touch screen or with a pen, a drag starts after the finger rests on the grip for 300 ms without moving more than 8 px. A swipe that starts on the grip scrolls the page, as anywhere else on the list.
- **Signal:** when the drag starts, the row lifts as before, and Android phones give a short vibration. iPhones don't let web pages vibrate, so the lift is the signal there.
- **Polls during a hold** don't reorder rows, so the row under the finger is the one that lifts.
- **Mouse:** unchanged. Pressing the grip starts dragging at once.
- **Scrolling during a drag:** the grip no longer blocks scrolling outright, because that also blocked swipes. Once a drag starts, the page stops the touch from scrolling, and dragging near the window's edge still scrolls, as in v0.12.0.
- **The browser's own long press:** the grip already turns off text selection and the iPhone's callout. It now also ignores the context menu, so Android's long press doesn't open one.

## Human test

1. On a phone, open a list long enough to scroll. Swipe up and down starting on the grips. The page scrolls, and no item moves.
2. Hold a grip still until the row lifts, then drag it to a new place and let go. On Android, the phone vibrates as the row lifts. The item stays where you dropped it.
3. Hold a grip and drag it near the bottom edge. The page scrolls while you hold it there.
4. Tap a grip briefly and let go. Nothing moves.
5. On a desktop, drag an item by its grip with the mouse. It starts at once, as before.

Record each step's result under Results.

## Results

### Human test, 2026-12-01

- **Run by:** the owner, on production, on a phone.
- **Result:** pass. The owner used the patch on a real grocery trip and reported it works well, so swipes scroll and holds drag. The numbered steps weren't recorded one by one, so review finding 3, a drift during the hold, showed no problem in use but wasn't checked on purpose.
- **Found:** nothing.
- **Changed:** nothing.

### Deploy, 2026-11-30

- **Run by:** Claude, with the owner's Fly account.
- **Result:** `fly deploy` built remotely, and machine version 16 passes its health check. `https://li.uselister.com/healthz` answers `ok`, and the served `list.js` has the hold.
- **Found:** nothing.
- **Changed:** nothing.
