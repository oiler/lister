# Code review of the M15 change

Created: 2026-12-01 11:11

An agent ran `/code-review high` on the uncommitted M15 change. Read-only. It found one important issue and eight nits; all nine are fixed before the commit. The Go fixes have tests that failed without them, and the export round trip was fuzzed for 20 seconds. The style switch, numbers, bullets, and checks coming back were checked in Chrome against a dev server.

## Findings and outcomes

| # | Finding | Outcome |
|---|---|---|
| 1 | A bullet or number item whose text starts with `[x]` or `[ ]` exported as a checkbox line, so import changed the style and the text | Fixed: export puts a backslash before such text, and before a leading backslash; import reads it back as text |
| 2 | After switching to bullets or numbers, checked items showed struck through and grouped until the next poll | Fixed: the page clears its local checks on the switch, and the poll brings the server's copy |
| 3 | The number marker was too narrow for "1000." | Fixed: a minimum width, so it grows |
| 4 | The options route took `"style": ""` as checkbox instead of `400` | Fixed |
| 5 | `set_checked` loaded the whole list to read its style | Fixed: it reads only the style |
| 6 | The import dialog and share dialog still spoke of checklists and checking off | Fixed: "Markdown list", and the share text says checking is for checkbox lists |
| 7 | `list_lists` didn't report the style, and its `itemsLeft` read as every item on other styles | Fixed: it reports the style, and the field's description says so |
| 8 | Screen readers didn't hear the numbers on a number list | Fixed: the number marker is readable; bullets stay hidden from screen readers |
| 9 | A stray indent and an overlong comment | Fixed |

## Follow-up: closing dialogs on a click outside

After the owner's test, the owner asked for the Options dialog to close on a click outside it, and the Share and Trash dialogs got the same. An agent ran `/code-review medium` on that change. It found four nits and one older issue; all five are handled.

| # | Finding | Outcome |
|---|---|---|
| 1 | On a phone, a tap outside to hide the keyboard closed Share and dropped a typed address | Fixed: a click outside while a text field has focus only leaves the field, and Share stays open while an address is typed but not added |
| 2 | An options save that failed after the dialog closed showed its error only in the closed dialog (older, now easier to hit) | Fixed: such errors also show in the bar at the bottom |
| 3 | The release record didn't say this change came after the first deploy | Fixed: it's listed as after the first deploy |
| 4 | `DESIGN.md` put the rule in the elevation table | Fixed: it's a list item under Navigation |
| 5 | The hit test had no test | Fixed: `outside` in `dialogs.js`, with tests |

