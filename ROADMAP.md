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
    - The owner shares a list by email address. Whether a list goes to one person or several is pending D92.
    - A shared user signs in with the same email flow, opens the list in a browser, and checks items off. Shared users can't add, edit, or remove items in v1.
    - A shared user's check-offs appear for others when the list refreshes.
- **Owner options, per list**
    - Hide items that a shared user checked. Off by default.
    - Hide items that the owner checked. Off by default.
- **Agents**
    - An MCP server lets an agent read lists, create lists, add items, and check items off, with the permissions of the person who connected it.

### How to know it works

The owner and one other person each use lister in their phones' browsers for a real grocery trip and a real wishlist, and no edits are lost. The owner adds an item to a list by asking Claude, and the item appears in the browser.

## Milestones

- **M1: Sign in.** A user signs in with an email link or code and signs out.
- **M2: Lists and items.** A user creates lists, adds items, and checks them off. Every edit saves and reaches the user's other devices.
- **M3: Sharing.** An owner shares a list by email, and the other person signs in and checks items off.
- **M4: Owner options and export.** The two hide-checked-items settings work, and a list exports as Markdown.
- **M5: MCP server.** An agent connects through OAuth and works with lists.
- **M6: Deploy.** Lister runs on the internet with real email delivery, after a security review.
