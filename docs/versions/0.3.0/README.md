# v0.3.0: sharing

Created: 2026-11-26 15:39

Milestone M3. An owner shares a list with one or more people by email address (D92). A shared person signs in with the same email flow, opens the list in a browser, and checks items off. Shared people can't add, edit, or remove items (D91). Sharing sends the other person an invite email, as D96 proposes.

## What the release changes

| Path | What it is |
|---|---|
| `internal/store/` | A third migration that adds shares and the invite log |
| `internal/lists/` | Roles, the access rules for shared people, and shares |
| `internal/web/api.go` | Share endpoints, and roles in list responses |
| `internal/web/` | The index's "Shared with you" section, and the invite email |
| `internal/web/static/js/`, `templates/list.html` | The share dialog, and a check-only view for shared people |

## Design

### Data

- **shares:** holds `list_id`, `email`, and `created_at`. A row's key combines the list with the email address, so someone can be invited before they have an account. Signing in with that address gives access.
- **invites:** `owner_id`, `list_id`, `email`, `created_at`. A log of invite emails, used only for limits. Removing a share doesn't remove its invite row.
- Limits: 20 people per list.

### Who can do what

| Action | Owner | Shared person | Anyone else |
|---|---|---|---|
| See the list and its items | Yes | Yes | 404 |
| Check items, and clear checks | Yes | Yes | 404 |
| Add, edit, or delete items | Yes | 403 | 404 |
| Rename or delete the list | Yes | 403 | 404 |
| See, add, or remove shares | Yes | 403 | 404 |

- The service checks access in one place, `access`, which returns the caller's role or an error.
- An owner can't share a list with their own address.
- Removing a share takes effect on the shared person's next request. Their open list page shows that the list is gone.
- Someone who opens a list they can't see, such as an invite link in a browser signed in with another address, sees "This list doesn't exist, it was deleted, or it isn't shared with the address you're signed in with" as soon as they try to change it.

### API

| Method and path | What it does |
|---|---|
| `GET /api/lists/{id}` | Adds `role` (`owner` or `shared`), and `owner` (the owner's email address) for a shared person |
| `GET /api/lists/{id}/shares` | The addresses the list is shared with. Owner only |
| `POST /api/lists/{id}/shares` | Shares the list with `{"email": "..."}` and sends the invite. Owner only |
| `DELETE /api/lists/{id}/shares/{email}` | Stops sharing with that address. Owner only |

### Invite email

- Sharing sends one plain-text email to the new address, which names the owner's address and links to the list. The subject doesn't include the list's name.
- Within a day, an owner sends at most 30 invites. They send at most one to any address, however many lists they share. An address gets at most 3 invites a day from everyone combined.
- Past a limit, the share still works, and the dialog says no email went out.
- If the email fails to send, the invite doesn't count against the limits.
- Email addresses must be printable ASCII, because other people see them, and Unicode allows invisible or direction-changing characters.

### Pages

- **Index:** the owner's lists, then a "Shared with you" section that names each list's owner.
- **Owner's list page:** a **Share** button opens a dialog that lists the people, with **Remove** for each, and a field to add an address.
- **Shared person's list page:** the title and items are read-only, with no add row, no delete buttons, and no **Share** or **Delete list**. A line says who shared it. Checkboxes work as usual.

## Human test

1. In Chrome, signed in as you, open a list with three items. Select **Share**, and add a second email address you can sign in as. The terminal shows the invite email with a link.
2. In Safari, sign in as the second address. The index shows the list under "Shared with you", with your address as the owner.
3. Open it in Safari. The title and items can't be edited, and there's no add row, **Share**, or **Delete list**. A line says who shared it.
4. Check an item in Safari. Within a few seconds, Chrome shows it checked.
5. Add an item in Chrome. Within a few seconds, Safari shows it.
6. In Chrome, remove the second address in the share dialog. Within a few seconds, Safari says the list is gone, and it's no longer in Safari's index.
7. Share the list with your own address. The dialog says you can't.

Record the result under "Results".

## Results

### Human test, 2026-11-26

- **Run by:** oiler
- **Result:** pass. The owner confirmed steps 1 to 7 in Chrome and Safari on one Mac.
- **Found:** nothing.
- **Changed:** nothing.

### Machine-led tests, 2026-11-26

- **Run by:** Claude
- **Result:** pass. `go vet`, `go test`, 27 `node --test` sync tests, and `tsc` are clean. Every sharing and invite rule has a mutation that turns its named test red.
- **Found:** an agent review over three rounds found no access-control holes. It found an invite-spam gap, and a dead end for people who open a list they can't see, plus several low issues.
- **Changed:** fixed before the commit, in `40dae7c`.

## Close-out

- [x] Every file in this folder listed under "This folder", and the human test recorded under "Results"
- [x] The version added to `CHANGELOG.md`
- [x] The milestone's row and log entry added to `docs/history.md`
- [x] The milestone removed from `ROADMAP.md`, so the next milestone is first in its list
- Release branch, tag, and next-branch steps don't apply: the project works on `master` and doesn't tag releases yet.
- Open: D96, whether to send invite emails, is in the Decision Queue. The release sends them.
