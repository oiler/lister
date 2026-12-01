# v0.14.0: List styles

Created: 2026-12-01 11:02

Milestone M15. A list shows its items with checkboxes, the default, or with bullets or numbers, set in the list's options.

Rulings: D136 (milestone order).

## This folder

| Path | What it is |
|---|---|
| `README.md` | This record |
| `reviews/2026-12-01-code-review.md` | The agent review of this release's change, and what changed because of it |

## What the release changes

| Path | What it is |
|---|---|
| `internal/store/` | `lists.style` |
| `internal/lists/` | `Options.Style`, checks hidden on bullet and number lists, export by style, and import that sets the style |
| `internal/web/` | The style in the options route, and the index's count |
| `internal/agent/` | `get_list` reports the style; `set_checked` refuses lists without checkboxes |
| `internal/web/static/js/list.js`, `list.html`, `app.css` | The Style choice in the options, and bullets or numbers in place of checkboxes |
| `internal/web/static/js/list.js`, `dialogs.js` | After the first deploy: the Options, Share, and Trash dialogs close on a click outside them |
| `ARCHITECTURE.md`, `DESIGN.md` | List styles |

## Design

### The style

- **Values:** `checkbox`, `bullet`, or `number`, in `lists.style`, default `checkbox`. It's one of the list's options, so only the owner sets it, and it applies for everyone who opens the list.
- **The options route** takes `"style"`. A page loaded before v0.14.0 leaves it out, which keeps the style as is, as `collab` already works. Any other value is `400`.
- **Agents:** `get_list` and `list_lists` include the style. `set_checked` on a bullet or number list returns an error that says the list has no checkboxes. Adding and editing items work as for any list.

### Checks on bullet and number lists

- **Kept, hidden:** checks stay in the database, unchanged. Every place that decides whether a person sees an item as checked also requires the checkbox style, so on other styles the list, export, the index's count, and **Delete checked items** all treat every item as unchecked. Switching back to checkboxes shows the checks again.
- **The check options:** the hide-checks options, Christmas mode, and **Move checked items to the end** keep their stored values but have no effect, and the options dialog hides them. The Christmas look and the shared person's note about hidden checks show only on checkbox lists.
- **Collab** isn't a check option, so it stays.
- **A check sent by a page loaded before the switch** still saves, hidden, rather than failing the page.

### The page

- **Bullets and numbers:** in place of the checkbox, a marker the checkbox's width: "•", or "1.", "2.", and so on in the list's order, with numbers in tabular figures and aligned right.
- **The options dialog:** a **Style** group first, with three radio buttons: **Checkboxes**, **Bullets**, and **Numbers**. A change saves at once, like the other options.
- **The index:** a checkbox list says "3 left", as now. A bullet or number list says "5 items".

### Export and import

- **Export,** and **Copy as Markdown,** write `- [ ] text` and `- [x] text` for checkboxes, `- text` for bullets, and `1. text`, `2. text` for numbers.
- **Import** sets the style from the Markdown: any item with `[ ]` or `[x]` makes a checkbox list; otherwise, a list whose items are all numbered makes a number list, and anything else a bullet list. `import_markdown` for agents follows the same rule.
- Export then import gives back the same style and items. Text that would read as a checkbox, such as "[x] done" on a bullet list, and text starting with a backslash, are exported with a backslash in front, which import removes.

## Human test

1. Open a list with some items checked. In **Options**, choose **Bullets**. Checkboxes become bullets, and the check options, including **Move checked items to the end**, are gone from the dialog. **Delete checked items** is gone.
2. Choose **Numbers**. Items are numbered 1, 2, 3 in order. Drag an item: the numbers follow the new order.
3. On a second device, or as a shared person, the list shows numbers within a few seconds.
4. Choose **Checkboxes** again. The earlier checks are back.
5. Turn on Christmas mode, then choose **Bullets**: the Christmas look goes. Choose **Checkboxes**: it's back.
6. In **Options**, tap **Copy as Markdown** on a number list and paste: `1. text` lines.
7. Import `1. one` and `2. two` from the index: the new list shows numbers. Import `- one`: bullets. Import `- [ ] one`: checkboxes.
8. On the index, a bullet list says "N items".

Record each step's result under Results.

## Results

### Human test, 2026-12-01

- **Run by:** the owner, on production.
- **Result:** pass. The owner reported everything looked great; the steps weren't recorded one by one.
- **Found:** on a desktop, a click outside the Options dialog didn't close it.
- **Changed:** the Options, Share, and Trash dialogs close on a click outside them, deployed second. See the follow-up in `reviews/2026-12-01-code-review.md`.

### Second deploy, 2026-12-01

- **Run by:** Claude, with the owner's Fly account.
- **Result:** `fly deploy` built remotely, and machine version 19 passes its health check. `https://li.uselister.com/healthz` answers `ok`, and the served `dialogs.js` is there.
- **Found:** nothing.
- **Changed:** nothing.

### Deploy, 2026-12-01

- **Run by:** Claude, with the owner's Fly account.
- **Result:** `fly deploy` built remotely, and machine version 18 passes its health check. `https://li.uselister.com/healthz` answers `ok`, and the served `list.js` has the style markers.
- **Found:** nothing.
- **Changed:** nothing.

## Close-out

- [x] Every file in this folder listed under "This folder", and the human test recorded under "Results"
- [x] The version added to `CHANGELOG.md`
- [x] The milestone's row and log entry added to `docs/history.md`
- [x] The milestone removed from `ROADMAP.md`, so the next milestone is first in its list
- Release branch, tag, and next-branch steps don't apply: the project works on `master` and doesn't tag releases yet.
- [x] The branch releases build on pushed to the remote, with the close-out commit
