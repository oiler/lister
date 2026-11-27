# Changelog

What shipped, for someone who uses it. The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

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
