# Changelog

What shipped, for someone who uses it. The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

## [0.16.2] - 2026-12-24

### Changed

- On a Christmas list, the header logo is red with white letters and green brackets, to match the red header.
- A list has a back arrow again, to the left of its title. The logo still goes back to your lists too.

## [0.16.1] - 2026-12-23

### Changed

- A new mark: a larger `li` with the brackets at the edges of the tile, in the browser tab and the home screen icon.
- The header is a navy band across the top of every page, with the written-out logo, `<lister>`.
- On a list, the logo takes you back to your lists; the back arrow is gone. On the lists page it shrinks to the small mark while you search. To update the home screen icon, remove lister from your home screen and add it again.

## [0.16.0] - 2026-12-02

### Added

- Checking an item draws a hand-drawn pen line through it. Unchecking removes it at once.
- lister has a mark: `<li>` on a navy tile, used in the header, the app icon, and the browser tab.
- An **Account** page, linked from the footer on every page, holds Import, Export all, connected agents, invite emails, Sign out everywhere, and Delete account. It replaces the Agents page.
- A list's **Options** can archive the list, or unarchive it, and set its tags.
- Leaving a list returns to the lists page with the same view, tag, search, and sort.

### Changed

- A new look: navy on paper, with one light theme. Dark mode is gone.
- The lists page has search and sort in its header, Active, Archived, and All with a Tags menu below, and **New list** floating at the bottom on a phone. Rows show a pin, an archive icon, up to two tags, and checked over total, such as 7/10.
- **Select** is gone: long press a list on a phone, or use the round mark beside it on a desktop.
- **Options** shows each person only what they can do. People a list is shared with can open it to view the trash, delete checked items, or leave the list.
- The sharing options moved from Options into **Share**.
- **Delete checked items** and **View trash** moved into Options.
- With checked items at the end, a checked item stays in place for a moment so you see the line drawn, then moves.
- Saved and Saving show as a small cloud beside the mark.

## [0.15.0] - 2026-12-01

### Added

- **Export all** at the bottom of the lists page downloads a zip with every list as a Markdown file, archived ones included. Check **Include lists shared with me** to add those lists, as you see them, in their own folder.

## [0.14.0] - 2026-12-01

### Added

- A list can show bullets or numbers instead of checkboxes: choose **Style** in its options. Checks are kept while hidden and come back when you switch to checkboxes again.
- Export and **Copy as Markdown** write bullet and number lists as `- item` and `1. item`.
- Importing Markdown picks the style: a checklist imports with checkboxes, a numbered list with numbers, and a plain list with bullets.

### Changed

- Clicking outside a list's Options, Share, or Trash dialog closes it, as **Done** does.

## [0.13.0] - 2026-12-01

### Added

- Deleted items go to the list's trash for 30 days. Right after a delete, **Undo** at the bottom of the page puts the item back where it was, and **Trash** below the list restores items later.
- **Delete checked items** below the list clears every checked item at once, such as after a grocery trip. With hidden checks, it deletes only the checks you can see.
- **Copy as Markdown** in a list's options copies the whole list, in the same format as **Export as Markdown**.
- With **Move checked items to the end** on, checked items show under a "Checked" heading, and **Add item** sits above it.

### Changed

- Staying signed in: a sign-in now lasts 30 days from the last time you use lister, not from when you signed in.
- Deleting an empty item is permanent and doesn't go to the trash.

## [0.12.1] - 2026-11-30

### Changed

- On a phone, hold an item's grip for a moment before dragging it, so swiping to scroll doesn't move items by accident. With a mouse, dragging starts at once, as before.

## [0.12.0] - 2026-11-30

### Added

- Press Enter on an item to add a new item below it. In the middle of the text, Enter splits the item in two; on an empty item, it moves you to **Add item**.
- Drag items by the grip at the start of each row to reorder them.
- On a keyboard, Alt+↑ and Alt+↓ (Option on a Mac) move an item up or down.
- A new order reaches your other devices, and everyone the list is shared with, like any other edit.

## [0.11.0] - 2026-11-30

### Added

- **Active**, **Archived**, and **All** views at the top of your lists. A list is always in one of them; only **Delete** removes it.
- Search your lists by title, filter by tag, and sort by last change, name, or date created.
- Select lists to archive, tag, pin, or delete several at once. Start with **Select**, a long press on a phone, or the round mark beside a list on a desktop.
- Tags, archive, and pin are your own: nobody you share with sees them.
- Pin one list to the top of your lists, from its options or from select mode.
- Deleting a list shared with you leaves it, and the owner keeps it.
- Claude sees your tags, and which lists are archived or pinned.

## [0.10.0] - 2026-11-30

### Added

- **Collab mode:** in a list's options, "Let people I share with add, edit, and remove items". Off by default. Only the owner renames or deletes the list, shares it, or changes its options.
- Claude can edit an item's text and rename your lists. On a shared list in collab mode, Claude can add and edit items for the person it acts for.

### Changed

- Editing an item someone else just removed now says the change wasn't saved, instead of losing it silently.

## [0.9.0] - 2026-11-28

### Added

- Connect Claude to lister: add `https://li.uselister.com/mcp` as a custom connector in Claude, or with `claude mcp add` in Claude Code. Claude can see your lists and lists shared with you, create lists, add items to your lists, and check items off. It can't rename, edit, delete, or share.
- You sign in to lister and allow the app on a page that names it and where it sends you back.
- **Agents**, at the bottom of your lists, shows connected apps and disconnects them. **Sign out everywhere** disconnects them all.
- **Import**, next to **New list**, makes a list from a pasted Markdown checklist. Claude can import one too.

## [0.8.0] - 2026-11-27

### Added

- **Copy link** in a list's share dialog.
- Adding lister to an iPhone's home screen shows its icon.
- A person a list is shared with can leave it.
- You can stop invite emails from the bottom of your lists, without needing an invite email.
- After stopping invites, you can turn them back on, from the same page or from the bottom of your lists.
- Each list shows when it was created and last edited. Checking items doesn't count as an edit.

### Changed

- A list left with no title and no items is removed.
- In Christmas mode, the phone's browser bar matches the page.

## [0.7.0] - 2026-11-27

### Added

- **Sign out everywhere**, at the bottom of your lists, signs you out on every device.
- **Delete account** removes your account and your lists, after a page that says what goes.

### Changed

- A browser you've signed in on keeps working for sign-in even if someone else requests codes for your address or guesses at them.
- If you come back to the code page after the code expired, the sign-in page says so, with your address filled in.
- Lister only answers at `li.uselister.com`; other addresses redirect there.

## [0.6.0] - 2026-11-27

### Added

- When a list's owner can't see what you check, the top of the list says so.
- An item that holds a web address shows a button that opens it.
- Christmas mode: on a gift list that hides what others check, the owner can turn on a holiday look, styled like a department-store window, for everyone who opens the list.

## [0.5.0] - 2026-11-27

### Added

- Lister runs at `https://li.uselister.com`, and sends real email.
- Invite emails have a link to stop all list invites to your address, and mail apps show an unsubscribe button for them. Lists already shared with you still work.

### Changed

- To stay within the daily email allowance, lister sends at most 10 sign-in emails a day to one address, and an owner sends at most 20 invites a day, down from 30. If lister has sent all the email it can for the day, the sign-in page says so.
- One account holds at most 10,000 items across its lists.

## [0.4.0] - 2026-11-26

### Added

- List options, for the owner: hide what others check from you, hide what you check from others, and move checked items to the end. Items always stay visible.
- Export a list as a Markdown file.

### Changed

- **Delete list** moved into the **Options** dialog.

## [0.3.0] - 2026-11-26

### Added

- Share a list with up to 20 people by email address. They get an email with a link.
- People you share with can see the list and check items off, but can't change it.
- Lists shared with you appear under "Shared with you", with the owner's address.
- Stop sharing with someone at any time.

### Changed

- Email addresses must use plain letters, numbers, and symbols. Addresses with accented or other non-ASCII characters can't sign in.

## [0.2.0] - 2026-11-26

### Added

- Make lists, with an optional title, and add items to them.
- Check items off. Checked items stay where they are, with a line through them.
- Every edit saves on its own, and the page shows whether it's saved.
- Changes reach your other open devices within a few seconds.
- Rename and delete lists.

## [0.1.0] - 2026-11-26

### Added

- Sign in with your email address. Lister emails you a six-digit code and a link, and either one signs you in. No passwords.
- Sign out.
