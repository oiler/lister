# v0.6.0: Christmas mode

Created: 2026-11-27 09:15
Last modified: 2026-11-27 10:52

Milestone M7. On a gift list, the owner turns on a holiday look, styled like a department-store window, for everyone who opens the list. Patch-sized, for testing with family today. The owner added two follow-ups: an open-link button on items that hold a web address, and a note telling shared people when the owner can't see their checks.

## What the release changes

| Path | What it is |
|---|---|
| `internal/store/` | A sixth migration: `lists.christmas` |
| `internal/lists/` | `Options.Christmas`, stored only with `HideSharedChecks` on, and shown to shared people |
| `internal/web/templates/list.html`, `static/js/` | The sub-option in **Options**, and the `christmas` class on the page |
| `internal/web/static/app.css`, `static/xmas/` | The holiday colors and the window-frame art |
| `DESIGN.md` | Christmas mode as the one exception to the quiet look |
| `internal/web/static/js/links.js`, `test/js/links.test.js` | Finds the web address in an item's text |

## Design

- **Option:** **Christmas mode, for everyone who opens this list** sits under **Hide what others check from me**, indented. It's disabled until its parent is on, and turning the parent off turns it off. The server enforces the same rule.
- **Who sees it:** the owner and shared people. Shared people normally see none of the hide options, but they see Christmas mode, so they can tell the owner hides their checks. On a gift list, that's reassuring rather than a leak.
- **Look:** see "Christmas mode" in `DESIGN.md`. The art sits in two fixed layers that never take clicks. The body's padding keeps the list clear of it: 3.25rem at the top, 3rem at the bottom, and 4rem on each side on screens 52rem and wider.

- **First paint:** the server renders the `christmas` class on the list page, so the page doesn't flash the normal colors before the list loads.

### Telling shared people their checks are hidden

- When the owner turns on **Hide what others check from me**, a shared person sees a note below the list: "<owner> won't see which items you check. Anyone else this list is shared with can." The short "Shared by" line stays at the top. The owner moved the note to the bottom because it's long.
- With Christmas mode on too, it reads as a gift list: "<owner> won't see which items you check, so you can pick a gift without spoiling the surprise. Anyone else this list is shared with can, so you won't pick the same thing."
- It says "which items" rather than "what": with D97's check takeover, the owner can sometimes tell an item was taken. An agent review caught the stronger first wording, and also that "others" was wrong for a list shared with one person.
- This reverses a v0.4.0 choice, where shared people learned none of the hide options. The owner asked for it on 2026-11-27. Shared people still don't learn whether the owner hides their own checks.

### Links in items

- Item text stays plain and editable. When it holds an `http` or `https` address, the row shows an open-link button (↗) between the text and the delete button, for the owner and shared people. It opens the address in a new tab, with `noopener noreferrer`.
- The first address in the text is used. Sentence punctuation after it, such as a period or a closing parenthesis that isn't part of the address, is left out.
- Long addresses wrap anywhere, so they fit on a phone.
- Pasting a description and an address on two lines already worked: the line break becomes a space.
- The button's label and tooltip name the site, such as "Open arcteryx.com in a new tab", so people can see where it goes before they tap.
- An agent review found no way for item text to make an unsafe link. It found a clipped textarea when the button first appeared, a slow punctuation trim that crafted text could use to freeze shared viewers' tabs, curly quotes and brackets kept in the address, a function older iPhones lack, and an unnamed button. All are fixed and tested.

## Human test

1. As the owner, open a list shared with a second address. In **Options**, **Christmas mode** is greyed out.
2. Turn on **Hide what others check from me**, then **Christmas mode**. The page turns cream and red, with the garland and snow. On a wide window, green snowflake panels line the sides.
3. Switch the device to dark mode. The page turns deep green with gold accents, and the text stays easy to read.
4. As the shared person, on a phone, open the list. It shows the same look within a few seconds, and the list keeps its full width.
5. Check an item, and use **Share**, **Options**, and the add-item row. The art doesn't block anything.
6. As the owner, turn off **Hide what others check from me**. **Christmas mode** turns off, and both views return to normal.

7. Paste `arc'teryx gamma mx jacket mens - small, black` and the jacket's address on the next line into the add-item row. The item shows on one line with the address wrapped, and a ↗ button. Tapping it opens the jacket page in a new tab. As the shared person, the button shows and works too.
8. As the owner, turn on **Hide what others check from me**. As the shared person, a note below the list says the owner won't see which items you check. Turn it off, and the sentence goes away within a few seconds.

Record the result under "Results".

## Results

### Human test, 2026-11-27

- **Run by:** oiler
- **Result:** pass, by the owner's close-out. The owner said Christmas mode looks great on the live site, and closed out the release without reporting the other steps one by one.
- **Found:** two follow-ups, both shipped in this release: the open-link button, and the note for shared people, which moved below the list because it was long.
- **Changed:** nothing more.

### Machine-led tests, 2026-11-27

- **Run by:** Claude
- **Result:** pass. `go vet`, `go test`, 28 `node --test` sync tests, and `tsc` are clean. The art hasn't been seen rendered by Claude: the screenshot run was declined, so the human test is the first look.
- **Found:** an agent review found no blocking bugs. It found the fixed art could cover a focused row, the disabled sub-option didn't say why, the normal theme flashed on load, and checked and muted text fell short on contrast in light mode. Also: an open tab from before the deploy turns Christmas mode off if the owner changes another option; the browser bar's color doesn't match; the accent red is close to the error red.
- **Changed:** scroll padding keeps focused rows clear of the art; the label says it needs the option above; the server renders the class; `--checked` and `--muted` are darker in Christmas mode. The old-tab case, the browser bar, and the two reds are accepted.

## Close-out

- [x] The human test recorded under "Results"
- [x] The version added to `CHANGELOG.md`
- [x] The milestone's row and log entry added to `docs/history.md`
- [x] The milestone removed from `ROADMAP.md`
