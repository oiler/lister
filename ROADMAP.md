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

- **M8: Hardening.** Lister is public, so close the M6 security review's open items before agents arrive.
    - Redirect any host other than `li.uselister.com`, such as `uselister.fly.dev`, except for the health check.
    - No directory listing under `/static/`, and a `Permissions-Policy` header.
    - Security event logging: rate-limit hits, code lockouts, and failed sign-ins, with addresses hashed. Keep addresses out of error logs, such as the share-removal path.
    - A per-user write limit, since every request needs the one database connection.
    - A site-wide brake on wrong codes, and a fix for locking a victim out of codes and sign-in emails.
    - "That code expired" on the sign-in page instead of a blank form.
    - Sign out everywhere, and delete my account.
- **M9: Everyday polish.** Quick wins from the first family use.
    - Copy list link.
    - Home screen icon on iPhone: PNG icons and `apple-touch-icon`.
    - Leave a shared list, and turn invites back on after stopping them.
    - Remove a list that ends up with no title and no items.
    - Show when a list was created and last changed.
    - In Christmas mode, match the phone browser bar's color to the page.
- **M10: MCP server.** Agents such as Claude read lists, create lists, add items, and check items off, with the permissions of the person who connected them.
    - An MCP server on the same service, built on the API, using the official Go MCP SDK.
    - Agents sign in through OAuth, with the email sign-in as the login page.
    - Markdown import, as a tool and in the browser: create a list from a Markdown checklist.
- **M11: Collab mode and live updates.**
    - A per-list option that lets shared people add and edit items (D91), for the shared grocery list. The MCP tools follow the same permission.
    - Live updates: another person's changes appear as they happen, instead of on the next refresh.
- **M12: Organizing lists.**
    - Tags on lists, and the index filtered by tag (D105: tags, not folders).
    - Archive a list, and delete from the index.
    - Filter and sort the index by name, last change, or date created.
    - Bulk actions on the index: archive, delete, or tag several lists at once.
- **M13: Insert and reorder items.**
    - Enter on an item adds the next item below it.
    - Drag to reorder, with a grip handle and pointer events for touch, and Alt+↑ and Alt+↓ for keyboards. A move syncs like a text edit.
