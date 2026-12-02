# v0.15.0: Export all lists

Created: 2026-12-01 19:29

Milestone M16. **Export all** in the lists page footer downloads a zip with one Markdown file per list, in the same format as a single export. A checkbox also includes lists shared with you.

Rulings: D136 (milestone order).

## This folder

| Path | What it is |
|---|---|
| `README.md` | This record |
| `reviews/2026-12-01-code-review.md` | The agent review of this release's change, and what changed because of it |

## What the release changes

| Path | What it is |
|---|---|
| `internal/lists/` | `ExportAll`, and the Markdown writer shared with `Export` |
| `internal/web/` | `GET /api/export`, which writes the zip, and file names with a number added when two match |
| `internal/web/templates/home.html`, `app.css` | **Export all** and its checkbox in the footer, next to **Delete account** |
| `ARCHITECTURE.md` | Export all |

## Design

### What the zip holds

- **Your lists:** every list you own, archived ones included, at the top of the zip, each as **Export as Markdown** writes it. An untitled list with no items, which lister discards on its own, is left out.
- **Shared lists,** when the checkbox is on: each list shared with you, in a `Shared with me/` folder, as you see it. A shared person's export uses the same rule as their page: when the owner hides their checks from shared people, those items export unchecked. Lists you left aren't shared with you, so they aren't included.
- **Trashed items** aren't included, as in a single export.

### File names

- **From titles,** as a single export: the title plus `.md`, or `list.md` when the title is empty, has characters other than letters, digits, spaces, dots, dashes, and underscores, or is a name Windows reserves, such as `Con` or `NUL`. The reserved-name rule applies to a single export too.
- **When two match** in the same folder, ignoring case, the second gets ` 2`, the third ` 3`, and so on: `Groceries.md`, `Groceries 2.md`. Matching ignores case because macOS and Windows file systems do, and folds case as Windows does, so `σ` and `ς` match.
- **The zip** is named `lister-YYYY-MM-DD.zip`, with the date in UTC.
- File names never hold a slash or start with a dot, so unzipping can't write outside its folder.

### The route

- `GET /api/export` returns the zip of your lists; `GET /api/export?shared=1` adds the shared ones. It needs a session, like every `/api` route, and returns `401` without one. A read, so no write limit applies.
- `GET /export` is the same for the footer's form, except that without a session it redirects to sign-in instead of showing the API's JSON error.
- A user with no lists gets a zip with no files in it, rather than an error.
- A list deleted or unshared while the zip is built is left out.
- The zip is built in memory before any of it is sent, so a failure returns an error, not a broken file. A user owns at most 10,000 items, and each shared list at most 1,000, so the zip stays small.

### The page

- In the lists page footer, next to **Delete account**: a form with an **Include lists shared with me** checkbox, off by default, and an **Export all** button. It's a plain form that sends `GET /export`, so it works without JavaScript and the browser downloads the file.

## Human test

1. On the lists page, with at least one archived list and two lists with the same title, tap **Export all** with the checkbox off. A file named `lister-<today>.zip` downloads.
2. Open the zip. Each of your lists is a `.md` file, the archived one included; the two with the same title are `Title.md` and `Title 2.md`. There is no `Shared with me` folder.
3. Open one file. It matches what **Export as Markdown** gives for that list.
4. Turn on **Include lists shared with me** and tap **Export all**. The zip now has a `Shared with me` folder with the lists shared with you.
5. As the owner of a list shared with you, turn on **Hide what I check from others**, check an item, and export again as the shared person: the item is unchecked in the file.
6. On a phone, tap **Export all**: the zip downloads, and the Files app opens it.

Record each step's result under Results.

## Results

### Human test, 2026-12-01

- **Run by:** the owner, on production.
- **Result:** pass. The owner reported all six steps passed.
- **Found:** nothing.
- **Changed:** nothing.

### Deploy, 2026-12-01

- **Run by:** the owner, with `fly deploy`, after Claude Code's auto mode blocked Claude from deploying.
- **Result:** machine version 20 passes its health check. Claude checked `https://li.uselister.com/healthz`, which answers `ok`. Signed out, `/export` redirects to `/signin` and `/api/export` returns `401`.
- **Found:** nothing.
- **Changed:** nothing.

## Close-out

- [x] Every file in this folder listed under "This folder", and the human test recorded under "Results"
- [x] The version added to `CHANGELOG.md`
- [x] The milestone's row and log entry added to `docs/history.md`
- [x] The milestone removed from `ROADMAP.md`, so the next milestone is first in its list
- Release branch, tag, and next-branch steps don't apply: the project works on `master` and doesn't tag releases yet.
- [x] The branch releases build on pushed to the remote, with the close-out commit
