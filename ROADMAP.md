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
- **Items**
    - Any user with access adds, edits, removes, and checks off items.
    - Every edit saves without a save action.
- **Sharing**
    - The owner shares a list with other people by email address. Pending D91 (what shared users can do) and D92 (one person or several).
    - A shared user signs in with the same email flow and sees the list.
    - Changes from another person appear within a few seconds. Pending D93.
- **Owner options, per list**
    - Hide items that a shared user checked. Off by default.
    - Hide items that the owner checked. Off by default.

### How to know it works

The owner and one other person each use lister on their own phones for a real grocery trip and a real wishlist, and both lists stay in sync without lost edits.

## Milestones

- **M1: Sign in.** A user signs in with an email link or code and signs out.
- **M2: Lists and items.** A user creates lists, adds items, and checks them off, and every edit saves.
- **M3: Sharing.** An owner shares a list by email, and the other person signs in and uses it.
- **M4: Owner options.** The two hide-checked-items settings work for owner and shared users.
- **M5: Deploy.** Lister runs on the internet with real email delivery, after a security review.
