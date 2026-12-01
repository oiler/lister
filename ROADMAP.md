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

v1 is complete. The milestones D104 set on 2026-11-27, M8 to M13, are finished. The order below is D136, from 2026-12-01, with the item trash added to M14 by D137: three small, defined milestones, then a larger one chosen after a discussion.

- **M14: Everyday polish II.**
    - **Sessions that renew with use:** a sign-in lasts 30 days from signing in, even for someone who uses lister daily (`auth.SessionTTL`). Extend it on use, at most once a day so every request doesn't write, and send a fresh cookie with the new expiry. Keep **Sign out everywhere** ending them all. On iOS, the home screen app keeps its own cookies apart from Safari, so it signs in separately either way.
    - **Delete all checked items:** one action that removes every checked item from a list, for clearing a grocery list after a trip. From the owner's ideas list, 2026-12-01.
        - For the owner, and shared people on a collab list.
        - With hidden checks, it removes only the checks the person can see.
        - No confirm dialog: the deleted items go to the trash, with **Undo** (D137).
    - **Trash and Undo for items (D137):** deleting is permanent today, for items and lists.
        - Every item delete, whether the × button, Backspace on an empty item, or delete all checked, shows an **Undo** bar for a few seconds. Undo puts the items back where they were.
        - Deleted items stay in the list's trash for 30 days, then are removed for good. A **Trash** view in the list's options restores them one at a time.
        - Anyone who can edit the list's items sees its trash: the owner, and shared people on a collab list. A restore syncs like any other edit.
        - Items in the trash don't count against the item limits.
        - Lists aren't covered: deleting a list keeps its confirm dialog.
    - **Copy list as Markdown:** a button that copies the whole list, title and every item with its check, in the export's format, next to **Export as Markdown**.
    - **A "Checked" heading:** with "Move checked items to the end" on, which shipped in v0.4.0, show the checked items under a "Checked" heading.
- **M15: List styles.** A list shows its items with checkboxes (the default), bullets, or numbers, set in the list's options.
    - Bullet and number lists have no checkboxes. Checks made before a switch are kept, hidden, and show again on switching back.
    - Bullet and number lists also hide the check options: the hide-checks options, Christmas mode, and **Move checked items to the end**.
    - The style applies for everyone who opens the list. Export writes `- text` or `1. text` to match.
    - Import sets the style from the Markdown: a checklist imports as checkboxes, a numbered list as numbers, and a plain bullet list as bullets. The owner can change it afterward in the list's options.
- **M16: Export all lists.** Download a zip with one Markdown file per list, in the same format as a single export.
    - A checkbox also includes lists shared with you, in their own folder, each as you see it, so hidden checks stay hidden.
    - File names come from list titles, as now, with a number added when two match.
    - The button sits next to **Delete account** in the lists page footer, as the way to take your data with you. It can move later.
- **M17: chosen after M16.** Either sharing to lister from a phone, Android first, which also covers the "mobile app" idea, or the marketing page with the logo and the MCP documentation. Both need a discussion before they're defined; their details are in `BACKLOG.md`.
