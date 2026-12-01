# Roadmap

Planned work, in order. When a milestone finishes, it moves to `docs/history.md`.

## v1 scope

### What it includes

- **Sign-in**
    - The user enters an email address and receives one email with both a sign-in link and a one-time code.
    - No passwords.
- **Lists**
    - A signed-in user creates a list. A name is optional.
    - The owner renames or deletes a list.
    - The owner exports a list as Markdown.
- **Items**
    - The owner adds, edits, removes, and checks off items.
    - Every edit appears at once and saves without a save action.
    - The owner's edits reach the owner's other devices within seconds.
- **Sharing**
    - The owner shares a list with one or more people by email address.
    - A shared user signs in with the same email flow, opens the list in a browser, and checks items off. Shared users can't add, edit, or remove items in v1.
    - A shared user's check-offs appear for others when the list refreshes.
- **Owner options, per list.** Items always stay visible. The first two settings hide only whether an item is checked.
    - Hide shared people's checks from the owner. Off by default. For example, the owner of a holiday wishlist doesn't see what family members picked.
    - Hide the owner's checks from shared people. Off by default.
    - Move checked items to the end. Off by default; checked items stay in place.

### How to know it works

The owner and one other person each use lister in their phones' browsers for a real grocery trip and a real wishlist, and no edits are lost.

## Milestones

v1 is complete. The milestones D104 set on 2026-11-27, M8 to M13, are finished. The order below is D136, from 2026-12-01, with M17 added by D142 the same day. M14 and M15 are finished; what remains is one small, defined milestone, a design pass, then a larger one chosen after a discussion.

- **M16: Export all lists.** Download a zip with one Markdown file per list, in the same format as a single export.
    - A checkbox also includes lists shared with you, in their own folder, each as you see it, so hidden checks stay hidden.
    - File names come from list titles, as now, with a number added when two match.
    - The button sits next to **Delete account** in the lists page footer, as the way to take your data with you. It can move later.
- **M17: Header, footer, and controls.** A front-end and design pass that organizes the controls added in v0.8 to v0.14 and gives the app a real header and footer. The designs are still being refined before the build starts.
    - A header on every page with a slot for the mark and a plain "lister" wordmark until the logo is chosen, and New list at the right of the index (D143).
    - An Account page replaces the Agents page and holds Sign out everywhere, Import, Export all, connected agents, invite emails, and Delete account. The index footer keeps the address, Sign out, and Account (D143).
    - The sharing options move from Options into the Share dialog; Delete list goes last in Options in red text; Leave moves below the items (D144).
    - Navy `#041e42` replaces the ink and the blue accent, links gain underlines, marigold `#ffbf2e` is a sparing accent never on controls, and dark mode goes. A hand-drawn pen strikethrough marks checked items.
    - `DESIGN.md` is updated with what's decided.
- **M18: chosen after M16.** Either sharing to lister from a phone, Android first, which also covers the "mobile app" idea, or the marketing page with the logo and the MCP documentation. Both need a discussion before they're defined; their details are in `BACKLOG.md`.
