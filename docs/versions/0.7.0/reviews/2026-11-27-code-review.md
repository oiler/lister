# Code review of the M8 change

Created: 2026-11-27 11:22

An agent ran `/code-review high` on the uncommitted M8 change. Read-only. It ran `go vet` and `go test`, which passed. It found two important bugs and six smaller ones; all eight are fixed, each with a test that a mutation of the fix turns red.

## Findings and outcomes

| # | Finding | Outcome |
|---|---|---|
| 1 | Deleting an account deleted the sign-in requests and sent invites that daily caps count, so delete and sign up again reset the site-wide invite cap | Fixed: sign-in requests stay until they age out, and the seventh migration makes `invites.owner_id` set to null instead of deleted with its user |
| 2 | Each sign-in added a device row, so signing in often on one browser pushed others out of the 10-device cap | Fixed: a sign-in replaces the browser's old device token |
| 3 | Wrong codes sent at once could all pass the brake's check before any took a token | Fixed: a try takes its token first, and a right code gives it back |
| 4 | Sign out everywhere left open sign-in requests usable for up to 15 minutes | Fixed: it closes them |
| 5 | A double-submitted Delete account showed an error page | Fixed: deleting an account that's gone is a no-op |
| 6 | The code page said "expired" for a request already used on another device | Fixed: it says the sign-in was already used |
| 7 | The delete page read "your 1 lists" and "0 lists shared with you" | Fixed: singular when 1, and the shared sentence only when there are any |
| 8 | Every refused write logged a line, so a stuck client could flood the log | Fixed: one `write_limited` line per user a minute |
