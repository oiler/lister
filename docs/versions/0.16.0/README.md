# v0.16.0: Header, footer, and controls

Created: 2026-12-01 19:27

Milestone M17. A front-end and design pass. It organizes the controls added in v0.8 to v0.14, gives the app a real header with a matching footer, and moves it to the navy palette with one light theme. `DESIGN.md` holds the visual design; this record holds how it's built and in what order.

Rulings: D149 (the `<li>` mark), D142 (M17 after M16), D143 (Account page), D144 (sharing options into Share), D145 (Options for everyone), D146 (Archive list in Options, with Tags), D147 (the pen stroke, prototyped first), and D148 (no flag for the pen stroke). Mockups: the [header and footer options page](https://claude.ai/artifact/VxSUgagkdzD3dSY52m4DoG).

M16, Export all lists, shipped as v0.15.0, so its **Export all lists** button moves to the Account page. This release started on a `v0.16.0` branch in a `lister-0.16.0` worktree, then moved to `master` before any code, at the owner's request.

## This folder

| Path | What it is |
|---|---|
| `README.md` | This record. The agent reviews' findings, and what changed because of them, are in each commit message, as `AGENTS.md` allows |

## What the release changes

| Path | What it is |
|---|---|
| `internal/web/static/app.css` | Navy tokens, no dark mode, new button styles, the header, the footer, the index, Options, and the pen stroke |
| `internal/web/templates/layout.html` | Shared header and footer partials; one `theme-color` |
| `internal/web/static/icon*.svg`, `icon-*.png`, `manifest.webmanifest` | The `<li>` tile as the app icon |
| `internal/web/static/mark.svg`, `wordmark.svg`, `favicon.svg` (new) | The `<li>` mark, the `<li>ster` wordmark, and the tighter favicon, as SVG paths |
| `scripts/mark.py` (new) | Draws the mark, wordmark, and icons from the font; the font itself isn't committed |
| `internal/web/templates/home.html`, `static/js/index.js` | The index: search with sort in the header, the row of views with tags, a floating **New list**, new rows, and select by long press |
| `internal/web/templates/list.html`, `static/js/list.js` | The list header, Options per role, sharing options in Share, Archive list with Tags, and the pen stroke |
| `internal/web/static/js/roles.js` (new), `test/js/roles.test.js` (new) | Which Options each person sees |
| `internal/web/static/js/back.js` (new), `test/js/back.test.js` (new) | The index's filters, kept in `sessionStorage` for the tab, so back from a list returns to them; only `view`, `tag`, `q`, and `sort` are kept |
| `internal/web/static/js/back-link.js` (new) | Points the list, Account, and delete account pages' back link at those filters, again when the browser restores a page from its back-forward cache |
| `internal/lists/lists.go` | A list's tags and archive for its owner, and `TagNames` |
| `internal/web/static/js/pen.js` (new), `test/js/pen.test.js` (new) | Which stroke shape an item gets, from its ID |
| `internal/web/web.go` | The Content-Security-Policy allows `data:` images, for the stroke's inline SVG |
| `internal/web/templates/account.html` (new), `agents.html` (removed) | The Account page |
| `internal/web/static/js/import.js` | The import dialog, opened from the Account page |
| `internal/web/oauth.go`, `web.go` | `GET /account`; `/agents` redirects to it; invite actions return to it |
| `internal/web/api.go` | A list's `tags` and `archived` for its owner |
| Sign-in, code, link, consent, stop, and delete templates | The signed-out header; consent and stop text name Account |
| `ARCHITECTURE.md`, `CHANGELOG.md` | The Account route and the release |

## Design

### Order of work

1. **The pen stroke,** first, so a problem on a real phone shows before the rest depends on it (D147). If it fails, stop and tell the owner; the fallback is a straight navy line-through.
2. **Tokens and theme:** navy, marigold, no dark mode.
3. **Header and footer partials,** then the signed-out pages.
4. **The Account page.**
5. **The list page:** header, Options per role, Share.
6. **The index.**

Each step is its own commit, reviewed before it's committed, and the app works after each one.

### The pen stroke

- **Markup:** each item's text field sits in a wrapper with a copy of its text, `aria-hidden`, over it. The copy has the field's font, padding, width, and `white-space: pre-wrap`, so it wraps the same way, and `pointer-events: none`, so taps reach the field. It lies over the field rather than behind it, so the stroke crosses the letters as a pen would. `list.js` updates the copy on every render, which each local edit and each poll triggers, and fills it only while the item is checked, so find in page doesn't match each item twice.
- **Where the stroke can't show:** in forced colors, which would paint the copy's text, the copy is hidden and the field gets a plain `line-through`. Dark mode did the same until step 2 removed it.
- **The stroke:** the copy's text is transparent. Its inline `span` carries the stroke as a background image of an inline SVG path, with `box-decoration-break: clone`, so each wrapped line gets its own stroke. The stroke's color is navy at 80% opacity.
- **Drawing:** checking an item moves `background-size` from `0% 100%` to `100% 100%` over 160 ms. Unchecking sets it to `0%` at once. With `prefers-reduced-motion: reduce`, there's no transition.
- **Wobble:** four filled path shapes, tapered and slightly tilted, in `app.css`. `pen.js` picks one with an FNV-1a hash of the item's ID, set as `data-pen` on the row, so a stroke looks the same everywhere.
- **Content-Security-Policy:** the shapes are `data:` SVG URLs, so the policy gains `img-src 'self' data:`. A `data:` image can't run script or reach another host.
- **With the Checked heading on:** a newly checked item moves to the checked list in the same frame, and browsers don't run a transition on a moved element, so its stroke appears without drawing. Accepted: the row jumps anyway.
- **Today's `line-through`** on the text field goes. The checked color stays.
- **Checks to make on real phones:** iOS Safari and Android Chrome; an item that wraps to three lines; an item edited while checked; the Christmas colors; bullet and number lists, which never show it.

### Tokens and theme

- `:root` gets the `DESIGN.md` values and `color-scheme: light`. The dark `@media` blocks go, including Christmas mode's.
- `--accent` and `--ink` become one `--navy`, with `--on-navy` for text on it. Controls use `--control`, which is navy, so Christmas mode can still turn controls red while its text and links stay navy. Links get `text-decoration: underline`.
- New button styles: `.button--outlined`, as tall as a primary button, and `.button--red` for red text actions. The pen stroke's dark-mode line-through goes with dark mode; forced colors keep it.
- `layout.html` keeps one `theme-color` meta, `#fbfaf7`, or `#fbf5ea` for Christmas. `list.js` stops setting `theme-dark`.

### Header and footer

- **Partials in `layout.html`,** as built:
    - `top`: the signed-out pages' head and header, with the `<li>ster` wordmark alone, since it already holds the mark's `<li>`.
    - `mark`: the mark. The index's header puts it in a link to `/` named "lister", which also clears a search or filter.
    - `back`: a back link to `/` holding the arrow and the mark, with the accessible name "All lists". The list, Account, and delete account pages use it; `top-back` wraps it for the delete account page.
    - `footer`: "Account:" and the address as one link to `/account`, with the address cut to 24 characters, its full text in `title`, and a **Sign out** form at the right.
- **Inline SVG:**
    - `web.go` reads `mark.svg` and `wordmark.svg` from the embedded files once, strips every comment, and hides the SVG from screen readers; the element around each one carries its name.
    - The `svg` template function draws them inline. `loadSVG` refuses at startup a file that doesn't begin with an `<svg>` tag.
- **The mark** is the D149 tile, inline SVG paths at 1.875rem, with the accessible name "lister". The wordmark is inline SVG paths too. Both come from the logo session's outlined glyphs; if those aren't in the repo when this step starts, ask the owner for them rather than drawing a placeholder.
- **App icons:** `icon.svg`, the PNG icons, and the maskable icon move to the same tile. Check the 16 px favicon reads before shipping, as `DESIGN.md` says.
- **How they're made:** `scripts/mark.py` outlines JetBrains Mono ExtraBold and writes every file. The font came from the `master` branch of `github.com/JetBrains/JetBrainsMono`, downloaded on 2026-12-01, which reports version 2.305; rebuilding from a later download may change the paths. The owner put it in `tmp/fonts/`, which git ignores.
    - **Favicon (D152):** at a true 16 px the full tile's four letters blur. `favicon.svg` crops tighter, with the letters across 98% of the tile and a smaller corner, so it reads at 32 device pixels, the size most screens draw a tab icon. D152 asks the owner to confirm, or to use `li` alone. `icon.svg`, which the manifest lists for installed apps, keeps the standard tile.
    - **iOS icon:** `icon-180.png` is square, since iOS rounds it and shows transparent corners as black. The maskable icon is full-bleed with the letters inside the safe circle.

### The Account page

- **Route:** `GET /account` renders `account.html`. `GET /agents` redirects to `/account` with `301`, for old bookmarks. `POST /agents/{grant}/disconnect`, `/invites/on`, and `/invites/off` redirect to `/account`.
- **Sections:** the full address, then **Markdown** (**Import a list**, **Export all lists** from v0.15.0), **Agents**, **Invite emails**, **Sessions** (**Sign out everywhere**), and **Delete account**, as `DESIGN.md` describes.
- **Import:** the import dialog moves from `home.html` to `account.html`. `import.js` works unchanged, since it opens a list after importing.
- **Text that names the old places:** the consent page says to disconnect from **Account**; the expired-invite message says to turn invites on from **Account**.
- **Footer:** the `footer` partial in `layout.html` takes the `foot` template function's data: the address cut to 24 characters plus an ellipsis, its full text as the title, and whether the page is Account, where the link isn't underlined and carries `aria-current`. The index, list, Account, and delete account pages end with it. The index loses its old footer and **Import** button, and its empty state links to Account for importing.

### The list page

- **Header:** `header-back`, then the status, then outlined **Share** (owner) and **Options** (everyone).
    - **At 320 px:** with the back link and mark, the status has about 29 px left beside two buttons, so "Not saved yet" ends in an ellipsis. Step 3 keeps it on one line without overflow. Below 23.5rem, the header's gaps and the outlined buttons' side padding tighten, so "Not saved yet" fits from 360 px; at 320 px it still ends in an ellipsis, which is accepted.
- **Options per role,** built by `list.js` from the role and collab, as it hides **Share** today:
    - **Owner:** Style, Order, My lists (Pin, and **Tags**), then **Delete checked items**, **View trash**, **Archive list**, **Export as Markdown**, **Copy as Markdown**, and **Delete list**.
    - **Collab:** **Delete checked items**, **View trash**, and **Leave list**.
    - **Shared:** **Leave list**.
    - The action rows sit in one column. **Delete checked items** shows only on a checkbox list with something checked, closes Options, and shows the Undo bar.
- **Archive and Tags** use `POST /api/lists/bulk` with the one list's ID, as **Pin** does (D120). Archiving returns to the index, without discarding a blank list; on an archived list the button reads **Unarchive list** and stays on the page. Pin, tag, and archive writes don't change the list's version, so a poll that left before one keeps the page's newer values. **Tags** opens a dialog like the index's, with plain checkboxes. `GET /api/lists/{list}` adds `tags` and `archived` for the owner, and the ETag includes them, as it includes `pinned`.
- **Share:** gains the **What they see and do** group, with the four sharing options moved from Options. Their routes don't change.
- **The list-actions row and the top bar's Leave** go.
- **Built as:** each Options control carries `data-for`: `owner`, `editor` (the owner, or a collab person), or `shared`. `roles.js` decides which show, and `list.js` hides the rest. The Order setting sits in a wrapper, so hiding it for a role and hiding it on bullet lists don't undo each other. The sharing options keep their IDs and save through the same request as the rest; a note in Share shows their result. The list page gets the person's tags from the server for the Tags dialog, from `TagNames`.
- **Tests:** the role table for Options in `test/js/roles.test.js`, and the API test for `tags` and `archived`, including that a shared person doesn't get them and that the ETag changes with them.

### The index

- **Header:** the index's header holds the search form: the field, named `q`, with a magnifier and the sort `select` drawn as the arrows icon, `aria-label="Sort"`. Pressing Enter submits the form, as does a new sort.
- **Views and tags row:** the view links, then the tags `select`, which belongs to the search form through `form="filters"`, so one submit carries `q`, `sort`, `tag`, and `view`.
- **Sort labels:** **Recent**, **Name**, and **Created**. The values don't change.
- **New list:** a link styled as the floating button, `position: sticky` at the bottom of `main`, so it stops above the footer. From 40rem up, it's in the header.
- **Rows:** checked over total from `Total - Unchecked`; pin and archive icons; at most two tags, then "+N". A shared row keeps its owner's name.
- **Select mode:** the **Select** button goes; long press and the desktop hover mark stay. The select bar's **Cancel** becomes a quiet × at its start, with the accessible name "Cancel".
- **Footer:** the shared partial. The old footer and its invite controls go to the Account page.
- **Empty index:** "No lists yet." with a link to import one from Account.
- **Built as:**
    - The header is `index-bar`, not a partial, since only the index has it.
    - The search form has the ID `filters`. The Tags `select` joins it with `form="filters"`, and `index.js` submits through `select.form`. Without the script, an **Apply** button submits; `index.js` removes it.
    - The sort `select` sits over its arrows icon at opacity 0, so a tap opens the phone's own picker.
    - The Tags menu shows only when the person has tags or a tag is chosen. Its text is 16 px, so iOS doesn't zoom.
    - Rows use the `sub`, `firstTags`, and `moreTags` template functions. The count and "+N" each carry hidden text for screen readers: "7 of 10 checked", "1 more tag".
    - The floating **New list** is the last child of `main`, with `position: sticky`, so it stops above the footer. From 40rem it's hidden, and the header's copy shows.
    - The select mark stays in the tab order when invisible and shows when focused, so the keyboard can start select mode without a **Select** button.
- **Checked in a 500 px Chrome window only:** the wide layout, with **New list** in the header and the hover select mark, is for the human test.

### What doesn't change

Routes and behavior other than those named above, the MCP tools, the database except reading tags for one list, and Christmas mode's frame and art.

## Human test

On a phone first, then a desktop browser.

1. Sign out, then open the app. The sign-in page shows the mark and "lister", and a full-width navy button. Sign in.
2. The index shows the mark and search in the header, Active, Archived, and All with **Tags** below, and **New list** at the bottom center. Scroll to the end: **New list** stops above the footer, which reads "Account:" and your address, then **Sign out**.
3. Search for a list, then change the sort with the arrows. Then choose a tag. Each keeps the others.
4. A pinned list shows a pin and sits apart; in **All**, an archived list is grey with a box; a list with three or more tags shows two and "+N"; counts read like "7/10".
5. Long press a list. The select bar replaces **New list**. Archive it, then cancel select mode with ×.
6. Open a list. The status sits beside the back arrow; **Share** and **Options** are outlined. Check an item: a pen line draws through it. Clear its checkbox: the line goes at once. Check an item that wraps to two lines: each line gets a stroke.
7. With reduced motion on in the phone's settings, check an item: the line appears without drawing.
8. Open **Options** as the owner. Settings, then one action per row. Archive the list from there, then unarchive it from the index. Add a tag from **Tags**.
9. Open **Share**. The four sharing options are there.
10. As a shared person on a collab list, open **Options**: **Delete checked items**, **View trash**, and **Leave list**. On a list that isn't collab, only **Leave list**.
11. Open **Account** from the footer. Disconnect nothing, but check every section is there. Open `/agents`: it lands on Account.
12. On a desktop, **New list** sits in the header, and hovering a row shows the round select mark.
13. On a desktop, press Tab from the search field: the first list's round select mark appears, and Space starts select mode.
14. In DevTools at 360 px, open a list and turn off the network: "Not saved yet" fits beside **Share** and **Options**. At 320 px it may end in "…".
15. On an iPhone, add the app to the home screen: the icon is the navy `<li>` tile with no black corners. The browser tab shows the tighter favicon (D152).

Record each step's result under Results, and anything that looked wrong on the phone.

## Results

### The pen stroke, 2026-12-01

The owner ran the pen stroke checks in Chrome DevTools' device mode at a phone width, in light mode, since a phone couldn't reach the Mac's dev server. Every check passed: wrapping over three lines, a long word, a link, editing while checked, dragging, the Checked heading, bullet and number styles, and reduced motion. Real iOS Safari and Android Chrome are still to check, in the full human test below.

### Deploy, 2026-12-01

- **Run by:** Claude, with `fly deploy`, at the owner's request, from `master` at `96dca2e`. The owner tests overnight on the deployed app.
- **Result:** machine version 21 passes its health check. Claude checked `https://li.uselister.com/healthz`, which answers `ok`. Signed out, `/account` redirects to `/signin`, `/agents` redirects to `/account` with `301`, the sign-in page shows the wordmark, `/static/favicon.svg` loads, and the Content-Security-Policy carries `img-src 'self' data:`.
- **Found:** nothing yet; the owner's human test follows.
- **Changed:** nothing.

### Redeploy, 2026-12-02

- **Run by:** Claude, with `fly deploy`, at the owner's request, from `master` at `91a981a`. It carries two rounds of the owner's feedback: Share without the phone keyboard, a shorter Options, tighter item rows and select bar, a held check before an item moves, the Account wordmark, a steady select mark on desktop, the status as an icon, and bigger bullets.
- **Result:** machine version 22 passes its health check; `/healthz` answers `ok`, and the served `app.css` has the new status styles.

### Redeploy, 2026-12-02, afternoon

- **Run by:** Claude, with `fly deploy`, at the owner's request, from `master` at `85a63e8`: the index keeps its filters when going in and out of lists.
- **Result:** machine version 23 passes its health check; `/healthz` answers `ok`, and `/static/js/back-link.js` loads.

### Human test, 2026-12-02

- **Run by:** the owner, on production after the deploys above, on phones and a desktop.
- **Result:** every step passed.
- **Found, and changed in the redeploys:** two rounds of feedback. Share no longer raises the phone keyboard; Options is shorter; item rows and the select bar are tighter; a checked item stays in place while its stroke draws before it moves under Checked; Account shows the wordmark; the desktop select mark no longer jumps; Saved and Saving are an icon; bullets are larger; and the index keeps its filters in and out of lists. One bug: in select mode on a desktop, a hovered row moved; fixed in `96dca2e`.
- **Found, not changed:** offline, an item added just before leaving the page is lost, after the browser's offline warning. Expected without offline support; noted on the backlog's **Offline use** item.
- **Backlog:** swipe actions, and changing your email address.

## Close-out

- [x] Every file in this folder listed under "This folder", and the human test recorded under "Results"
- [x] The version added to `CHANGELOG.md`
- [x] The milestone's row and log entry added to `docs/history.md`
- [x] The milestone removed from `ROADMAP.md`, so the next milestone is first in its list
- The tag step doesn't apply: the project doesn't tag releases yet.
- [x] `master` pushed to the remote, with the close-out commit
