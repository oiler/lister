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

v1 is complete. `BACKLOG.md` lists what's next after these, starting with the MCP server.

- **M7: Christmas mode.** For testing with family over the holidays.
    - **Christmas mode** is a sub-option of **Hide what others check from me** in a list's **Options** dialog, because that option marks a gift list. Off by default, and off whenever its parent is off.
    - When it's on, everyone who opens that list sees it styled like a department-store holiday window: holiday colors in light and dark mode, and art around the edges, such as a garland, snowflakes, and snow.
    - The art is original SVG drawn for lister and served from the app, so there are no license questions or outside requests, and the Content Security Policy stays as it is.
    - On a phone, the side art drops away so the list keeps its full width.
    - Only the look changes. Items, checks, and the hide options work the same. Shared people can tell from the look that the owner hides their checks, which suits a gift list.
