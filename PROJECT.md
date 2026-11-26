# Lister

Why the product exists and what guides its tradeoffs.

- **Owner:** oiler
- **Started:** 2026-11-26

## Purpose

Lister lets a person make a list in seconds, keep it for themselves, or share it with the people who need it. It sits between Google Keep's quick notes that always save and Elfster's shared wishlists. Common uses include a grocery list for a household, a holiday wishlist for family, and a checklist before a trip.

## Who it's for

- **List owners:** people who want a list without setup. They need a fast sign-in, lists that save every edit, and control over what the people they share with can see.
- **Shared users:** family members and partners who receive a list by email. They need to open it, use it, and check items off without learning a new tool.

## Principles

- **Lightweight over featureful.** When a feature adds a screen, setting, or step, leave it out unless a core use case needs it.
- **Nothing to save.** Every edit saves on its own. No list ever asks for a name or a save action before it keeps the user's work.
- **Sign-in stays minimal.** Users sign in with an email link or a one-time code. No passwords.
- **The owner controls visibility.** Settings that hide checked items default to showing everything, and only the owner changes them.

## Design vision

Lister feels like a sticky note: open it, type, done. It works first on a phone held in one hand in a store, and it works on a desktop too. Lists are the whole interface, with little chrome around them.
