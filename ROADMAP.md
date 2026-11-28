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

v1 is complete. The order below is D104, from 2026-11-27: small back-end and front-end milestones around the two large ones.

- **M11: Collab mode.**
    - A per-list option that lets shared people add, edit, and remove items (D91, D115), for the shared grocery list. The MCP tools follow the same permission.
    - Agents gain `edit_item` and `rename_list` (D116).
    - Live updates moved to the backlog (D114).
- **M12: Organizing lists.**
    - Tags on lists, and the index filtered by tag (D105: tags, not folders).
    - Archive a list, and delete from the index.
    - Filter and sort the index by name, last change, or date created.
    - Bulk actions on the index: archive, delete, or tag several lists at once.
- **M13: Insert and reorder items.**
    - Enter on an item adds the next item below it.
    - Drag to reorder, with a grip handle and pointer events for touch, and Alt+↑ and Alt+↓ for keyboards. A move syncs like a text edit.
