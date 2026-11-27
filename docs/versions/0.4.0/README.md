# v0.4.0: owner options and export

Created: 2026-11-26 17:16

Milestone M4. The owner sets three options per list, and exports a list as Markdown. Items always stay visible. The two hide options hide only whether an item is checked.

Rulings from the owner, 2026-11-26:

- Shared people see each other's checks, so two people don't pick the same gift.
- Each item has one check state for everyone. The hide options change only what a viewer sees.

## What the release changes

| Path | What it is |
|---|---|
| `internal/store/` | A fourth migration that adds the options and `checked_by` |
| `internal/lists/` | Options, the per-viewer check view, and the Markdown export |
| `internal/web/api.go` | The settings and export endpoints |
| `internal/web/static/js/`, `templates/list.html` | An **Options** dialog, and ordering for "move checked items to the end" |

## Design

### Options

| Option | Default | Effect |
|---|---|---|
| Hide shared people's checks from me | Off | The owner sees an item a shared person checked as unchecked |
| Hide my checks from shared people | Off | Shared people see an item the owner checked as unchecked |
| Move checked items to the end | Off | Checked items, as the viewer sees them, sort below the others |

- Only the owner changes options. Changing one increases the list's version, so other open pages catch up.
- Shared people see the move-to-end option, because it changes their order, but not the two hide options.

### Checks

- Each item stores `checked` and `checked_by`, the user who last checked it. Clearing a check clears both.
- What a viewer sees:
    - **The owner:** an item is checked unless a shared person checked it and the owner hides shared people's checks.
    - **A shared person:** an item is checked unless the owner checked it and the owner hides their own checks.
- Checking an item sets `checked_by` to the person who checked it, even if it was already checked. This is the cost of one check state, which the owner accepted. It works in both directions, which the owner accepted in D97:
    - If the owner hides shared people's checks and checks an item a family member already picked, the check becomes the owner's.
    - If the owner hides both their own and shared people's checks, and a family member checks an item the owner checked, the check becomes the family member's and disappears from the owner's view. The owner can tell someone took that item.
    - Checking and then clearing an item that looked unchecked to you also clears the other person's real check.
- A check with no `checked_by`, made before this release, is never hidden. It shows the same as it did before.
- Versions change on every check, including hidden ones, so the owner can tell that something changed, but not what or who. Turning a hide option on or off updates open pages at once.
- The index's unchecked count uses the same view.

### Export

- `GET /api/lists/{id}/export` returns the list as Markdown: the title as a heading, and one task-list line per item, `- [ ]` or `- [x]`, using the owner's view. Owner only.
- The browser downloads it as `<title>.md`. A title that isn't letters, digits, spaces, dots, dashes, or underscores falls back to `list.md`. Non-ASCII letters go in the header's `filename*` field.
- Export waits for edits that haven't sent yet, so they're in the file.

### API

| Method and path | What it does |
|---|---|
| `GET /api/lists/{id}` | Adds `options`. Shared people get only `checkedLast` |
| `PUT /api/lists/{id}/options` | Sets `{"hideSharedChecks", "hideOwnerChecks", "checkedLast"}`. Owner only |
| `GET /api/lists/{id}/export` | The Markdown export. Owner only |

### Pages

- The owner's top bar holds **Share** and **Options**. The **Options** dialog has the three settings, **Export as Markdown**, and **Delete list**.

## Human test

1. In Chrome, as the owner, open a list with three items shared with a second address. In Safari, sign in as the second address and open it.
2. In Chrome, open **Options** and turn on **Hide shared people's checks from me**.
3. In Safari, check the first item. Chrome keeps showing it unchecked. Safari shows it checked.
4. In Chrome, turn the option off. Within a few seconds, Chrome shows the first item checked.
5. Turn on **Hide my checks from shared people**. In Chrome, check the second item. Safari keeps showing it unchecked.
6. Turn on **Move checked items to the end**. In both browsers, checked items move below the others, each by what that browser shows as checked.
7. In Chrome, select **Export as Markdown**. The file has the title as a heading, and `- [x]` or `- [ ]` for each item.
8. In Safari, there's no **Options** button.

Record the result under "Results".

## Results

### Human test, 2026-11-26

- **Run by:** oiler
- **Result:** pass. The owner confirmed steps 1 to 8 in Chrome and Safari on one Mac.
- **Found:** nothing.
- **Changed:** nothing.

### Machine-led tests, 2026-11-26

- **Run by:** Claude
- **Result:** pass. `go vet`, `go test`, 28 `node --test` sync tests, and `tsc` are clean. Every option, masking, and export rule has a mutation that turns its named test red.
- **Found:** an agent review over three rounds found two medium issues about hidden checks: old checks counting as the owner's, and the reverse takeover. It also found several low ones.
- **Changed:** old checks are never hidden. The reverse takeover is documented, and D97 asks whether to keep it. The rest is fixed in `c2b65e7`.

## Close-out

- [x] Every file in this folder listed under "This folder", and the human test recorded under "Results"
- [x] The version added to `CHANGELOG.md`
- [x] The milestone's row and log entry added to `docs/history.md`
- [x] The milestone removed from `ROADMAP.md`, so the next milestone is first in its list
- Release branch, tag, and next-branch steps don't apply: the project works on `master` and doesn't tag releases yet.
- D97, the reverse takeover: the owner accepted it as documented, on 2026-11-26.
