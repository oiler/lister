# Design system of lister

Created: 2026-11-26 13:10

The visual system for lister's browser app. `PROJECT.md` holds the design intent; this file holds the specifics.

## 1. Visual theme and atmosphere

Lister looks like a sticky note on a clean desk. The list is the whole interface: no sidebar, no toolbar, and as little chrome as the task allows. Typing goes straight into the list, and nothing asks to be saved.

The app is quiet and dense enough to show a full grocery list on one phone screen. One accent color marks the few actions, and checked items fade instead of disappearing.

**Key characteristics:**

- **Background model:** a warm paper-white page in light mode, and a soft charcoal page in dark mode. Lists sit directly on the page, without cards.
- **Type:** the system font stack, so lister loads no web fonts.
- **Signature weight:** 400 for items and 600 for list titles. Nothing heavier.
- **Accent:** one blue, only on primary buttons, links, focus rings, and checkboxes.
- **Borders:** hairline dividers between items, and no boxes.

## 2. Color palette and roles

Each token has a light and a dark value. The page follows `prefers-color-scheme`.

### Background surfaces

- **Page** (`#fbfaf7` / `#1c1c1e`): the page background.
- **Raised** (`#ffffff` / `#2a2a2d`): menus and the sticky add-item bar.
- **Hover** (`#f1efe9` / `#323236`): row hover on pointer devices.

### Text and content

- **Ink** (`#1f1f1f` / `#ececec`): item text and titles.
- **Muted** (`#6b6b6b` / `#a0a0a5`): placeholders, counts, and the "Saving" status.
- **Checked** (`#9a9a9a` / `#76767b`): checked item text, with a line through it.

### Brand and accent

- **Accent** (`#2f55c8` / `#7f9cf0`): primary buttons, links, checkboxes, and focus rings.
- **On accent** (`#ffffff` / `#10131c`): text on accent backgrounds.

### Status colors

- **Error** (`#b3261e` / `#f2b8b5`): failed saves and form errors.
- **Offline** (`#8a5a00` / `#e0b060`): the "Not saved yet" status.

### Border and divider

- **Divider** (`rgba(0,0,0,0.08)` / `rgba(255,255,255,0.08)`): lines between items.
- **Field** (`rgba(0,0,0,0.24)` / `rgba(255,255,255,0.24)`): input borders.

### Overlay

- **Scrim** (`rgba(0,0,0,0.4)`): behind a confirm dialog, such as deleting a list.

## 3. Typography rules

### Font family

- **Primary:** `system-ui`, fallbacks: `-apple-system, "Segoe UI", Roboto, sans-serif`
- **Monospace:** none. Lister shows no code.
- **OpenType features:** `tabular-nums` on counts.

### Hierarchy

| Role | Font | Size | Weight | Line height | Letter spacing | Notes |
|------|------|------|--------|-------------|----------------|-------|
| List title | Primary | 1.375rem | 600 | 1.3 | -0.01em | Editable in place |
| Item | Primary | 1.0625rem | 400 | 1.45 | 0 | 17 px, iOS's body size, so the page doesn't zoom on focus |
| Index row title | Primary | 1.0625rem | 600 | 1.3 | 0 | One line, truncated |
| Meta | Primary | 0.875rem | 400 | 1.4 | 0 | Counts and status |
| Button | Primary | 1rem | 600 | 1 | 0 | |

### Principles

- Inputs are at least 16 px, so iOS Safari doesn't zoom when one is focused.
- Hierarchy comes from weight and color, not size.

## 4. Component stylings

### Buttons

- **Primary:** accent background, on-accent text, `0.625rem 1rem` padding, `0.5rem` radius, no border. Hover darkens by 8%. Focus shows a 2 px accent ring offset by 2 px. Use one per screen at most, such as **New list**.
- **Quiet:** transparent background, accent text, same padding. Use for **Sign out**, **Delete list**, and other rare actions.

### Cards and containers

None. Lists sit on the page. The index shows lists as rows separated by dividers.

### Inputs and forms

- **Item row:** a grip, then a 1.375rem checkbox, then an item text field with no border. The row has a divider below it. The text field wraps over several lines and grows to fit.
- **Grip:** six dots at the start of each item row, 2rem wide, for people who can edit items. Always visible on touch screens; on hover and focus with a mouse. A mouse drags at once; a finger or pen holds the grip still for 300 ms first, so a swipe that starts on it scrolls the page. Dragging it lifts the row on the raised color with the level 1 shadow, and the other rows move aside. With checked items last, a row can't be dragged into the other group.
- **Enter on an item:** at the end of the text, adds an empty item below; in the middle, splits the text into a new item below; at the very start, adds an empty item above. A new item takes the check of the item it came from. Enter on an empty item removes it and moves to the add row, and an empty item made by Enter goes away when focus leaves it.
- **Moving by keyboard:** Alt+↑ and Alt+↓ (Option on a Mac) in an item's text move it one place, keeping the cursor. A hidden live region announces "Moved to 3 of 10".
- **Add item:** a row at the end of the items with a "+" icon and the placeholder "Add item". Enter, or leaving the row, adds the item; focus stays in the add row for the next one. With checked items under their heading, the add row sits above the heading, at the end of the unchecked items.
- **Checked heading:** with **Move checked items to the end** on and something checked, the checked items sit in their own list under a muted 0.875rem "Checked" heading.
- **List actions:** a row of quiet buttons below the items, for people who can edit items: **Delete checked items**, shown when something is checked, and **Trash**. Deleting checked items asks nothing; Undo and the trash cover a mistake.
- **Undo bar:** after a delete, a bar along the bottom on the raised color with the level 1 shadow: "Deleted "milk"" or "Deleted 4 items", and a quiet **Undo** on the right. It goes after 6 seconds, but not while the pointer or focus is in it. Deleting an empty item shows no bar.
- **Trash:** a dialog listing deleted items, newest first, each with its text, a muted "Deleted today at 3:40 PM", and a quiet **Restore**. A line says items stay for 30 days.
- **Title:** a borderless field with the placeholder "Title". It can stay empty.
- **List styles:** the options dialog starts with a **Style** group of radio buttons: **Checkboxes**, **Bullets**, and **Numbers**. Bullet and number lists show a muted marker in the checkbox's 3rem place, "•" centered or "1." aligned right in tabular figures, and the dialog hides the check options. The index's count reads "5 items" for them instead of "3 left".
- **Checkbox:** uses `accent-color` with the accent token. A checked item stays where it is, and its text takes the checked color with a line through it.

### Badges and pills

None in M2.

### Navigation

- **Top bar:** "lister" on the left links to the index. A back arrow replaces it on a list page. No hamburger menu.
- **Delete list:** a quiet button at the end of the list page's top bar. It opens a confirm dialog.
- **Collab:** the owner's option "Let people I share with add, edit, and remove items" changes a shared person's page.
    - It shows the add row, editable item text, and the remove button.
    - The title stays read-only, and **Share** and **Options** stay hidden.
    - The line under the title says "You can add, edit, and check items."
- **Leave:** for a shared person, a quiet button at the end of the list page's top bar, where the owner's **Share** and **Options** sit. It opens a confirm dialog.
- **Closing dialogs:** dialogs that end with **Done** (Options, Share, Trash) also close on a click outside them.
    - A click outside while a text field has focus only leaves the field, so a tap that hides a phone's keyboard keeps the dialog.
    - Share stays open while an address is typed but not added.
    - Dialogs that ask to confirm, such as deleting a list, close only by their buttons or Escape.
- **Copy link:** a quiet button at the bottom left of the share dialog, across from **Done**. Its result shows in the dialog's note.
- **Dates:** a muted 0.8125rem line below the items: "Created Nov 27 · Edited today at 3:40 PM".
- **Index views:** below the heading, a row of rounded links: **Active**, **Archived**, and **All**. The current one is bold on the hover color.
- **Filter bar:** a search field, a tag menu, and a sort menu in one row on a desktop. On a phone, search takes a full row and the two menus share the next. Menus apply on change.
- **Row labels:** tags show under the title as small muted outlined labels. "Pinned" and "Archived" use the same shape in the accent color.
- **Select mode:** a quiet **Select** button left of **Import**, a long press on a row on a phone, or the round mark that shows left of a hovered row on a desktop.
    - The selection mark is a round outline, filled with the accent when selected, so it doesn't look like an item's square checkbox.
    - Each row gains a checkbox, and a tap selects instead of opening.
    - A bar sticks to the bottom with the count, then quiet **Archive**, **Tag**, **Pin**, and **Delete**, and a primary **Cancel**. Each action ends select mode, so the bar never needs a **Done**.
    - **Tag** opens a dialog of the person's tags with checkboxes, mixed when only some selected lists have the tag, and a field to add a new one.
- **Import:** a quiet button left of **New list** on the index. It opens a dialog with a text box for a Markdown checklist, a note for errors, and **Cancel** and **Import**.
- **Agents:** a page listing each connected agent by the name it gave itself, with when it connected and was last used, and a quiet **Disconnect** button on each row.
- **Consent:** a narrow page that names the app in bold, the person's address, what the app can do, and the host it returns to, with **Cancel** and a primary **Allow** at the right.
- **Index footer:** "Signed in as", then **Sign out**, **Sign out everywhere**, **Agents**, and **Delete account** as quiet buttons in a row that wraps on a phone. **Delete account** opens its own page, which says what goes and ends with a danger button. With invites on, a quiet **Stop invite emails** button sits in the row. When the address has invites turned off, a line above the row says so, with a quiet **Turn invites on** button.

### Image treatment

None, except the app icon and Christmas mode's art.

### Christmas mode

The one exception to the quiet look. When the owner turns on Christmas mode for a list, a sub-option of **Hide what others check from me**, that list looks like a department-store holiday window for everyone who opens it.

- **Colors:** a cream page with a deep red accent (`#a8192b`) in light mode, and a deep green page with a gold accent (`#f0b64a`) in dark mode.
- **Frame:** a red valance and an evergreen garland with ornaments across the top, and a snow drift along the bottom. On screens 52rem and wider, green side panels with stencilled white snowflakes.
- **Art:** original SVG in `internal/web/static/xmas/`, fixed to the window's edges. It never takes clicks, and the page's padding keeps it off the list.
- **Only the look changes:** layout, components, and behavior stay the same.

## 5. Layout principles

### Spacing system

- **Base unit:** 0.25rem (4 px).
- **Scale:** 4, 8, 12, 16, 24, 32, 48 px.
- **Item rows:** 12 px vertical padding, so each row is at least 48 px tall.

### Grid and container

- One column, `max-width: 40rem`, centered.
- Side gutter of 16 px on phones and 24 px from 40rem up.

### Whitespace philosophy

Tight between items, so a whole list fits on screen, and generous around the title and the add-item row, so they're easy to tap.

### Border radius scale

- **Small** (`0.375rem`): inputs.
- **Medium** (`0.5rem`): buttons and menus.
- **Full** (`999px`): the status pill.

## 6. Depth and elevation

| Level | Treatment | Use |
|-------|-----------|-----|
| 0 | None | The page, rows, and the title |
| 1 | `0 1px 2px rgba(0,0,0,0.08), 0 2px 8px rgba(0,0,0,0.06)` | Menus, the status pill, and the Undo bar |
| 2 | `0 8px 24px rgba(0,0,0,0.18)` | Dialogs |

**Shadow philosophy:** shadows mark things that float over the list, and nothing else.

## 7. Do's and don'ts

### Do

- Save on every keystroke after a short pause, and show a quiet status: "Saving", "Saved", or "Not saved yet".
- Keep checked items visible and in place.
- Keep every tap target at least 44 by 44 px.
- Keep focus where the user expects it after adding, checking, or deleting an item.

### Don't

- Don't add a **Save** button.
- Don't require a title.
- Don't add confirmation dialogs for anything except deleting a whole list.
- Don't animate more than a 150 ms fade or slide, and respect `prefers-reduced-motion`.
- Don't load web fonts, icon fonts, or images for icons. Use inline SVG or text characters.

## 8. Responsive behavior

### Breakpoints

| Name | Width | Key changes |
|------|-------|-------------|
| Phone | under 40rem | 16 px gutters |
| Wide | 40rem and up | 24 px gutters |

### Touch targets

At least 44 by 44 px. The checkbox's tap area covers the row's full height and 48 px of width.

### Collapsing strategy

There's nothing to collapse: the layout is one column at every width.

### Image behavior

Not applicable.

## 9. Agent prompt guide

### Quick color reference

- Page `#fbfaf7` / `#1c1c1e`
- Ink `#1f1f1f` / `#ececec`
- Muted `#6b6b6b` / `#a0a0a5`
- Accent `#2f55c8` / `#7f9cf0`
- Divider `rgba(0,0,0,0.08)` / `rgba(255,255,255,0.08)`

### Example component prompts

- "An item row: a checkbox and a borderless text field that grows to fit, a hairline divider below, at least 48 px tall, with no visible save action."
- "The list index: list titles as rows with a muted count of unchecked items on the right, and one **New list** primary button at the top. Untitled lists show "Untitled" in the muted color."

### Iteration guide

- When a screen feels busy, remove chrome before shrinking text.
- Check every change on a phone-width viewport first, then on desktop.
- Check light and dark mode before calling a change done.
