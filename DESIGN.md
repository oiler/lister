# Design system of lister

Created: 2026-11-26 13:10
Last modified: 2026-12-23 17:30

The visual system for lister's browser app. `PROJECT.md` holds the design intent; this file holds the specifics. The header, footer, control layout, and colors in this file are the M17 design (D142 to D148); the mockups are in the [header and footer options page](https://claude.ai/artifact/VxSUgagkdzD3dSY52m4DoG). The mark is D149; the explorations that led to it, and the directions set aside, are on the [brand directions page](https://claude.ai/artifact/FY7Gfrou7LFjNyQU6GsZ1d).

## 1. Visual theme and atmosphere

Lister looks like a sticky note on a clean desk, written in navy ink. The list is the whole interface: no sidebar, no toolbar, and as little chrome as the task allows. The one band of chrome is a navy header across the top, which carries the brand (2026-12-23). Typing goes straight into the list, and nothing asks to be saved.

The app is quiet and dense enough to show a full grocery list on one phone screen, held in one hand. The main action sits where a thumb rests. Checked items fade instead of disappearing.

**Key characteristics:**

- **Background model:** a warm paper-white page. Lists sit directly on the page, without cards. There's one light theme and no dark mode.
- **Type:** the system font stack for everything people read and type. Monospace appears only in the mark and wordmark, drawn as SVG paths, so lister still loads no web fonts.
- **Signature weight:** 400 for items and 600 for list titles and buttons. 700 only for page headings on the signed-out pages.
- **Ink:** navy for text and every control. Links are underlined, since navy sits close to body text.
- **Accent:** marigold, sparingly, in the mark's angle brackets only. Never on a control.
- **Personality:** one hand-drawn thing, the pen stroke through a checked item. Everything else is geometric, rounded, and quiet.
- **Borders:** hairline dividers between items, and no boxes.

## 2. Color palette and roles

One value per token. The page sets `color-scheme: light`.

### Background surfaces

- **Page** (`#fbfaf7`): the page background.
- **Raised** (`#ffffff`): dialogs, menus, the select bar, and the Undo bar.
- **Hover** (`#f1efe9`): row hover on pointer devices, the current view, and the search field's fill.

### Text and controls

- **Navy** (`#041e42`): item text, titles, links, primary buttons, outlined buttons, quiet button text, checkboxes, focus rings, and the pen stroke.
- **Muted** (`#6b6b6b`): placeholders, counts, tag labels, the status, and menu labels.
- **Checked** (`#9a9a9a`): checked item text, under the pen stroke.
- **On navy** (`#ffffff`): text on navy backgrounds.

### Brand

- **Marigold** (`#ffbf2e`): the angle brackets in the mark and wordmark. Never on a control, a link, or a status.

### Status colors

- **Error** (`#b3261e`): failed saves, form errors, and red text actions such as **Delete list**.
- **Offline** (`#8a5a00`): the "Not saved yet" status.

### Border and divider

- **Divider** (`rgba(0,0,0,0.08)`): lines between items, and the footer's top edge.
- **Field** (`rgba(0,0,0,0.24)`): input borders, tag label outlines, and the select mark's outline.

### Overlay

- **Scrim** (`rgba(0,0,0,0.4)`): behind a dialog.

## 3. Typography rules

### Font family

- **Primary:** `system-ui`, fallbacks: `-apple-system, "Segoe UI", Roboto, sans-serif`
- **Monospace:** JetBrains Mono ExtraBold, in the mark and wordmark only, outlined to SVG paths. Nothing people read or type is set in monospace (D149).
- **Serif:** `ui-serif, Georgia, "Times New Roman", serif`, for the marketing site's dictionary entry only, so it reads like a printed dictionary. It loads no web font (v0.17.0).
- **OpenType features:** `tabular-nums` on counts.

### Hierarchy

| Role | Font | Size | Weight | Line height | Letter spacing | Notes |
|------|------|------|--------|-------------|----------------|-------|
| List title | Primary | 1.375rem | 600 | 1.3 | -0.01em | Editable in place |
| Item | Primary | 1.0625rem | 400 | 1.45 | 0 | 17 px, iOS's body size, so the page doesn't zoom on focus |
| Index row title | Primary | 1.0625rem | 600 | 1.3 | 0 | One line, truncated |
| Signed-out heading | Primary | 1.375rem | 700 | 1.2 | -0.01em | Sign in, code, and consent |
| Meta | Primary | 0.875rem | 400 | 1.4 | 0 | Counts, status, and the footer |
| Tag label | Primary | 0.6875rem | 500 | 17 px | 0 | |
| Button | Primary | 1rem | 600 | 1 | 0 | |

### Principles

- Inputs are at least 16 px, so iOS Safari doesn't zoom when one is focused.
- Hierarchy comes from weight and color, not size.

## 4. Component stylings

### Buttons

Every button shares one shape: `0.625rem 1rem` padding, `0.5rem` radius, at least 44 px tall. They differ in how loud they are.

- **Primary:** navy background, white text, no border. Hover darkens by 8%. Use one per screen at most: **New list** on the index, **Allow** on the consent page.
- **Outlined:** the primary button's shape and size with a 1.5 px navy border, navy text, and no fill. The padding shrinks by the border's width, so it's exactly as tall as a primary button. Use for the list page's **Share** and **Options**.
- **Quiet:** transparent background, navy text. Use for rare actions, such as **Copy link**, **Done**, and **Restore**.
- **Red text:** a quiet button in the error color, for actions that destroy or leave: **Delete list**, **Leave list**, and **Delete account** on the Account page.
- **Danger:** error background and page-colored text, for the confirm button in a dialog or page that asks before deleting.
- Focus shows a 2 px navy ring offset by 2 px.

### Cards and containers

None. Lists sit on the page. The index shows lists as rows separated by dividers.

### Header

- **The band (2026-12-23):** every page's header is a navy band across the full width, its contents lined up with the page's column. The logos' navy tiles melt into it. On the band, text and icons are white; the search field is white at 14% on navy; outlined buttons are white; **New list** is white with navy text; focus rings are white. The status uses white at 78%, a pale amber for "Not saved yet", and a pale red for errors, which read on navy. The browser's theme color is navy, so a phone's toolbar continues the band. On a Christmas list the band is Christmas mode's red, like its controls, and the theme color stays cream. The logo's tile turns red with it, its letters stay white, and its brackets turn green (`#6fbf85`) in marigold's place (2026-12-24).
- **Signed-in pages:** the `<lister>` wordmark at the left (2026-12-23). On list, Account, and delete account pages, the logo itself is the link back to the index. The header has no back arrow, which looked out of place on the band; a list page has one beside its title instead (2026-12-24). On the index the wordmark is the link's own target, and on a phone it gives way to the smaller mark while search is in use, so the field has room. On phones narrower than 22.5rem, the back link shows the mark instead of the wordmark, so the list header still fits **Share** and **Options**. The logo carries the accessible name "lister", or "All lists" in a back link.
- **Signed-out pages:** sign in, code, link, invites, and consent show the `<lister>` wordmark, and nothing else. Someone arriving from an email may not know the app yet. The wordmark is already a tag on a navy tile, so the mark isn't repeated beside it.
- **The mark (D149):** the HTML tag `<li>`, the list item that lister is made of, in JetBrains Mono ExtraBold on a navy tile.
    - The tile is navy `#041e42` with a 24% corner radius. `li` is white and large in the middle; the marigold `<` and `>` sit near the tile's left and right edges, the same space from the letters on both sides, so the tile itself reads as the tag (D202, option B, chosen 2026-12-23, replacing D152's tighter favicon).
    - The header mark, the favicon, and the app and home screen icons are all this one tile. It replaced a narrower first version with all four characters in a row, which ran together at a tab's size. The owner tried B and D, a `<>` as the `i`'s dot, on a phone before choosing; both are on the [narrower marks page](https://claude.ai/artifact/3cprQZ87nimhwuFdibAZcc).
    - In the header it fills the 1.875rem slot.
    - The wordmark is `<lister>` in the same face, on a navy tile as tall as the mark: the whole name inside the tag, in white, with the marigold brackets near the tile's edges, the same space from the name on both sides, as on the mark (D203, 2026-12-23). It replaced `<li>ster`, whose brackets sat tight around `li` like the first mark.
    - Glyphs ship as SVG paths, not live text. JetBrains Mono is under the SIL Open Font License, which allows this.
    - Platforms shape some icons themselves: the iOS home screen icon is square, since iOS rounds it, and the Android maskable icon is full-bleed navy with the mark shrunk to fit its safe circle.
- No hamburger menu.

### Footer

- On every signed-in page: one line, with **Account:** and the person's address as one link to the Account page at the left, and a quiet **Sign out** at the right.
- The address shows at most 24 characters, then an ellipsis. Its full text is the link's `title`, and the Account page shows it in full.
- The footer sits at the end of the page, with a divider above it. It's not fixed to the screen.
- On the Account page the link isn't underlined, since it's the current page.

### Index

- **Header:** the wordmark, or the mark while search is in use, then a search field that fills the rest of the row. From 40rem up, the field stops at about 20rem and **New list** sits at the header's right.
- **Search field:** filled with white at 14% on the navy band, white text, no border, `0.5rem` radius, a magnifier at the start, and the placeholder "Search lists". At its end, an up-and-down arrows icon opens the sort choices: **Recent**, **Name**, and **Created**. The icon is a plain HTML `select` drawn as an icon, so each phone shows its own picker, and its tap area runs the field's full height. The arrows are white at 75% on **Recent** and full white on any other sort.
- **Views and tags row:** below the header, **Active**, **Archived**, and **All** as rounded links, with the current one in 600 weight on the hover color. At the row's right, a quiet **Tags** menu: a muted "Tags" label, the value in navy ("All" or a tag's name, cut with an ellipsis past 10 characters), and a small chevron. It's a plain HTML `select`, and it applies on change. One tag filters at a time.
- **Heading:** the "Lists" heading is hidden visually and kept for screen readers.
- **New list:** on a phone, a sticky primary button centered at the bottom. It's 48 px tall, starts with a "+", and has the level 1 shadow. It stops just above the footer at the end of the page. The page keeps enough space at the end for the last row to clear it.
- **Rows:** the title in 600 weight, then a muted count at the right in tabular figures. A checkbox list shows checked over total, such as "7/10". Other styles show the item count, such as "5 items".
- **Pinned:** pinned lists come first, with a navy pin icon after the title and 1rem of extra space below the group. No heading or box.
- **Archived:** in the **All** view, an archived list's title is muted, with a muted archive-box icon after it.
- **Icons:** inline SVG, 13 px, each with an accessible name ("Pinned", "Archived").
- **Tags:** under the title, as small muted outlined labels, at most two. More than two adds a dashed label with the rest's count, such as "+2".
- **Shared with you:** a muted 0.875rem heading, and each row shows the owner's name in muted text after the title.
- **Empty index:** "No lists yet." with **New list** and a link to import a Markdown list from the Account page.

### Select mode

- On a phone, a long press on a row starts it. On a desktop, a round mark shows left of a hovered row, in the margin, and stays there in select mode, so it doesn't move when chosen. There's no **Select** button.
- The selection mark is a round outline, filled with navy when selected, so it doesn't look like an item's square checkbox.
- A tap selects instead of opening.
- A bar on the raised color takes New list's place at the bottom: a quiet × that cancels, the count as a number, then quiet **Archive**, **Tag**, **Pin**, and **Delete**, with tighter padding so the bar stays on one line on a phone. Each action ends select mode.
- **Tag** opens a dialog of the person's tags with checkboxes, mixed when only some selected lists have the tag, and a field to add a new one.

### List page

- **Back arrow:** a `←` left of the title, in the controls' color, so it's red in Christmas mode, with a 44 px tap area and a hover fill. It leads back to the index as the logo does, with the same filters, and lines up with the items' left edge (2026-12-24).
- **Header:** the logo, which leads back to the index, then the status beside it. **Saved** and **Saving** are a small muted cloud, with a check or an up arrow, whose words stay for screen readers and as a tooltip. "Not saved yet" and the error states show their words, in 0.8125rem text in the band's status colors. At the right, white-outlined **Share** for the owner, and white-outlined **Options** for everyone.
- **Back:** returns to the index as the person left it in this tab: its view, tag, search, and sort. So do archiving, deleting, and leaving a list, and the logo on the Account and delete account pages.
- **Title:** a borderless field with the placeholder "Title". It can stay empty. Only the owner edits it.
- **Below the items:** the dates, then the footer. There's no action row.
- **Dates:** a muted 0.8125rem line: "Created Nov 27 · Edited today at 3:40 PM".

### Items

- **Item row:** a grip, then a 1.375rem checkbox, then an item text field with no border. The row has a divider below it. The text field wraps over several lines and grows to fit.
- **Checkbox:** uses `accent-color` with navy. A checked item stays where it is, and its text takes the checked color under the pen stroke.
- **Pen stroke:** checking an item draws a hand-drawn navy line through its text, at 80% opacity, in about 160 ms.
    - A copy of the item's text lies over the text field, wrapped the same way, with its own text transparent and taps passing through. It carries the stroke, since a text field can't. Each line of a wrapped item gets its own stroke.
    - A CSS width transition draws it, with no script. The stroke's slight wobble comes from the item's ID, so it looks the same on every load and device.
    - Unchecking removes it at once. With `prefers-reduced-motion`, it appears without drawing.
    - There's no flag or setting for it (D148). If it fails on real phones, a later release removes it in favor of a straight navy line-through.
- **Grip:** six dots at the start of each item row, 1.5rem wide, with a press area that reaches into the page gutter to 40 px, for people who can edit items. Always visible on touch screens; on hover and focus with a mouse. A mouse drags at once; a finger or pen holds the grip still for 300 ms first, so a swipe that starts on it scrolls the page. Dragging it lifts the row on the raised color with the level 1 shadow, and the other rows move aside. With checked items last, a row can't be dragged into the other group.
- **Enter on an item:** at the end of the text, adds an empty item below; in the middle, splits the text into a new item below; at the very start, adds an empty item above. A new item takes the check of the item it came from. Enter on an empty item removes it and moves to the add row, and an empty item made by Enter goes away when focus leaves it.
- **Moving by keyboard:** Alt+↑ and Alt+↓ (Option on a Mac) in an item's text move it one place, keeping the cursor. A hidden live region announces "Moved to 3 of 10".
- **Add item:** a row at the end of the items with a "+" icon and the placeholder "Add item". Enter, or leaving the row, adds the item; focus stays in the add row for the next one. With checked items under their heading, the add row sits above the heading, at the end of the unchecked items.
- **Checked heading:** with **Move checked items to the end** on and something checked, the checked items sit in their own list under a muted 0.875rem "Checked" heading. An item checked on this page stays in place for 600 ms, so its pen stroke draws where the person is looking, then moves; one checked on another device moves at once.
- **List styles:** bullet and number lists show a muted marker in the checkbox's place, a drawn 7 px dot on bullet lists, centered on the first line, and "1." aligned right in tabular figures on number lists.
- **Undo bar:** after a delete, a bar along the bottom on the raised color with the level 1 shadow: "Deleted "milk"" or "Deleted 4 items", and a quiet **Undo** on the right. It goes after 6 seconds, but not while the pointer or focus is in it. Deleting an empty item shows no bar.

### Options dialog

One column, top to bottom: settings, then actions one per row, then **Done**. Each person sees only what they can do (D145).

- **Owner:**
    - **Style:** radio buttons for **Checkboxes**, **Bullets**, and **Numbers**.
    - **Order:** **Move checked items to the end**, on checkbox lists.
    - **My lists:** **Pin to the top of my lists**, and a **Tags** row that opens the tag dialog for this list (D146).
    - Actions: **Delete checked items** (only when something is checked), **View trash**, **Archive list** (D146), which reads **Unarchive list** on an archived list, **Export as Markdown**, **Copy as Markdown**, then **Delete list** in red text.
- **Shared person who can edit (collab):** **Delete checked items**, **View trash**, then **Leave list** in red text.
- **Shared person who checks items off:** **Leave list** in red text.
- **Delete checked items** closes Options, asks nothing, and shows the Undo bar. **Delete list** and **Leave list** open a confirm dialog.

### Share dialog

- The owner only. The people the list is shared with, each with a quiet **Remove**, and an email field with a primary **Add**.
- **What they see and do:** the sharing options, as checkboxes (D144):
    - **They can add, edit, and remove items.** A shared person's page then shows the add row, editable item text, and the remove button. The title stays read-only, and the line under the title says "You can add, edit, and check items."
    - **Hide what they check from me**, with **Christmas mode** as its sub-option.
    - **Hide what I check from them.**
- **Copy link:** a quiet button at the bottom left, across from **Done**. Its result shows in the dialog's note.

### Trash

A dialog listing deleted items, newest first, each with its text, a muted "Deleted today at 3:40 PM", and a quiet **Restore**. A line says items stay for 30 days.

### Account page

Replaces the Agents page (D143). One column, with the person's full address at the top, then sections with muted headings, one action per row:

- **Markdown:** **Import a list**, which opens the import dialog, and **Export all lists**.
- **Agents:** each connected agent by the name it gave itself, with when it connected and was last used, and a quiet **Disconnect**. With none connected, a line says how to connect one.
- **Invite emails:** whether lister emails the person when someone shares a list, and **Stop invite emails** or **Turn invites on**.
- **Sessions:** **Sign out everywhere**.
- **Delete account:** last, below a divider, in red text. It opens the delete account page, which says what goes and ends with a danger button.

### Signed-out pages

- One narrow column, 28rem at most, under the mark-and-wordmark header, with no footer.
- The main button is primary and runs the column's width, such as **Email me a sign-in code**.
- **Consent:** names the app in bold, the person's address, what the app can do, and the host it returns to, with a quiet **Cancel** and a primary **Allow** at the right. A last line says the app can be disconnected from **Account**.

### The marketing site

`uselister.com`, in `site/public/` (v0.17.0). It shares the app's tokens and the navy header band, in its own `site.css`.

- **Layout:** one 40rem column under the navy band with the `<lister>` wordmark, a footer with **Privacy**, and no JavaScript.
- **The opening:** a dictionary entry in the serif: the headword `lis·ter` at 2.75rem, both pronunciations with their languages in italics, the part of speech, the origin in brackets in muted text, two numbered senses with an italic example, then a primary **Start a list** button to the app.
- **Sections:** sentence-case headings at 1.25rem in the system font, each with a short bulleted list or a paragraph.
- **The closing:** a divider, then the email field and a primary **Start a list** side by side, wrapping on a narrow phone. The field's label is for screen readers only. It posts to the app's sign-in.
- **The privacy page:** the same column, with plain sections and bulleted facts.

### Closing dialogs

- Dialogs that end with **Done** (Options, Share, Trash) also close on a click outside them.
- Share and Tags focus their heading when they open, not their text field, so a phone doesn't raise its keyboard until the person taps the field.
- A click outside while a text field has focus only leaves the field, so a tap that hides a phone's keyboard keeps the dialog.
- Share stays open while an address is typed but not added.
- A confirm dialog closes only with its own buttons or the Escape key. Deleting a list is one example.

### Badges and pills

Tag labels only, as described under **Index**.

### Image treatment

None, except the mark, the app icon, and Christmas mode's art.

### Christmas mode

The one exception to the quiet look. When the owner turns on Christmas mode for a list, a sub-option of **Hide what they check from me**, that list looks like a department-store holiday window for everyone who opens it.

- **Colors:** a cream page (`#fbf5ea`) with a deep red (`#a8192b`) in navy's place on controls and the header band. Text stays navy. The header logo is red with white letters and green brackets (`#6fbf85`, the garland's green lightened to 3.3:1 on the red).
- **Frame:** a red valance and an evergreen garland with ornaments across the top, and a snow drift along the bottom. On screens 52rem and wider, green side panels with stencilled white snowflakes.
- **Art:** original SVG in `internal/web/static/xmas/`, fixed to the window's edges. It never takes clicks, and the page's padding keeps it off the list.
- **Only the look changes:** layout, components, and behavior stay the same.

## 5. Layout principles

### Spacing system

- **Base unit:** 0.25rem (4 px).
- **Scale:** 4, 8, 12, 16, 24, 32, 48 px.
- **Item rows:** 12 px vertical padding, so each row is at least 48 px tall.

### Grid and container

- One column, `max-width: 40rem`, centered. Signed-out pages use 28rem.
- Side gutter of 16 px on phones and 24 px from 40rem up.

### Whitespace philosophy

Tight between items, so a whole list fits on screen, and generous around the title and the add-item row, so they're easy to tap. Each row above the lists has one job: the header finds lists, and the views row chooses which ones show.

### Border radius scale

- **Small** (`0.375rem`): inputs.
- **Medium** (`0.5rem`): buttons, the search field, and menus.
- **Large** (`0.75rem`): the floating **New list** button.
- **Full** (`999px`): view links, tag labels, and the select mark.

## 6. Depth and elevation

| Level | Treatment | Use |
|-------|-----------|-----|
| 0 | None | The page, rows, and the title |
| 1 | `0 1px 2px rgba(0,0,0,0.08), 0 2px 8px rgba(0,0,0,0.06)` | Menus, the Undo bar, the select bar, and the floating **New list** |
| 2 | `0 8px 24px rgba(0,0,0,0.18)` | Dialogs |

**Shadow philosophy:** shadows mark things that float over the list, and nothing else.

## 7. Do's and don'ts

### Do

- Save on every keystroke after a short pause, and show a quiet status: "Saving", "Saved", or "Not saved yet".
- Keep checked items visible and in place.
- Keep every tap target at least 44 by 44 px.
- Keep focus where the user expects it after adding, checking, or deleting an item.
- Put the screen's main action where a thumb reaches it on a phone.
- Give every action on many lists a route on one list too, inside its Options.

### Don't

- Don't add a **Save** button.
- Don't require a title.
- Don't add confirmation dialogs for anything except deleting or leaving a whole list, or deleting lists or an account.
- Don't animate more than a 150 ms fade or slide, except the 160 ms pen stroke, and respect `prefers-reduced-motion`.
- Don't load web fonts, icon fonts, or images for icons. Use inline SVG or text characters.
- Don't put marigold on a control.
- Don't add a dark mode. Paper and navy is a light idea.

## 8. Responsive behavior

### Breakpoints

| Name | Width | Key changes |
|------|-------|-------------|
| Phone | under 40rem | 16 px gutters; **New list** floats at the bottom center; select by long press |
| Wide | 40rem and up | 24 px gutters; **New list** moves into the header; select by the hover mark |

### Touch targets

At least 44 by 44 px. The checkbox's tap area covers the row's full height and 44 px of width.

### Collapsing strategy

There's nothing to collapse: the layout is one column at every width. Only **New list** moves.

### Image behavior

Not applicable.

## 9. Agent prompt guide

### Quick color reference

- Page `#fbfaf7`
- Navy `#041e42`
- Muted `#6b6b6b`
- Marigold `#ffbf2e`, the mark's angle brackets only
- Divider `rgba(0,0,0,0.08)`

### Example component prompts

- "An item row: a checkbox and a borderless text field that grows to fit, a hairline divider below, at least 48 px tall, with no visible save action."
- "The list index: the mark and a filled search field in the header, Active, Archived, and All with a Tags menu below, list titles as rows with a muted checked-over-total count on the right, and a navy **New list** button floating at the bottom center."

### Iteration guide

- When a screen feels busy, give each row one job, then remove chrome before shrinking text.
- Check every change on a phone-width viewport first, then on desktop.
