# v0.7.0: hardening

Created: 2026-11-27 11:11
Last modified: 2026-11-27 13:46

Milestone M8. Lister is public, so this release closes the open items from the M6 security review (`docs/versions/0.5.0/reviews/2026-11-27-security-review.md`, items 7, 8, 10, 13, and 16 to 19) before agents arrive in M10.

Rulings: D104 (milestone order), D106 (known-device cookie), and D107 (keyed hashes in logs). The owner accepted D106 and D107 on 2026-11-27, after the release was built to their recommendations.

## This folder

| Path | What it is |
|---|---|
| `README.md` | This record |
| `reviews/2026-11-27-code-review.md` | The agent review of this release's change, and what changed because of it |

## What the release changes

| Path | What it is |
|---|---|
| `internal/store/` | A seventh migration: `devices`, `login_requests.known`, and `invites.owner_id` set to null instead of deleted with its user |
| `internal/auth/` | Known devices, `Pending`, sign out everywhere, and account deletion |
| `internal/web/` | The host redirect, `/static/` without listings, `Permissions-Policy`, security events, the per-user write limit, the wrong-code brake, the expired-code message, and the account pages |
| `internal/web/templates/`, `static/app.css` | The index footer's new buttons, and `delete.html` |
| `cmd/lister/` | `LISTER_LOG_KEY`, and the canonical host from `LISTER_BASE_URL` |
| `DESIGN.md`, `ARCHITECTURE.md` | The index footer, the host redirect, and security events |

## Design

### Host redirect (review item 13)

- Outside dev mode, a request whose `Host` isn't the host of `LISTER_BASE_URL` gets a 308 redirect to the same path and query on `https://li.uselister.com`. The target host never comes from the request, so it can't be an open redirect.
- `/healthz` is exempt, because Fly's health check calls the machine directly.

### Static files and headers (items 18 and 19)

- A path under `/static/` that ends in `/` answers 404, so no folder lists its files.
- Every response carries `Permissions-Policy: accelerometer=(), camera=(), geolocation=(), gyroscope=(), magnetometer=(), microphone=(), payment=(), usb=()`. Clipboard stays allowed for M9's copy-link button.

### Security events (item 17)

- Each event is one `WARN` log line, `security event`, with `event`, `ip`, and, when known, `email`.
- `ip` is the per-IP limit's key (an IPv4 address or an IPv6 /64). `ip` and `email` are hashed with HMAC-SHA-256 keyed by `LISTER_LOG_KEY`, cut to 16 hex characters. The same address always gets the same hash, so an attack on one address shows up, and the owner can check a hash with the key. Without the key, the service makes a random one at start and logs a warning, so hashes match only until the next restart (D107).
- Events:
    - `signin_ip_limited`, `signin_address_limited`, `signin_budget_spent`
    - `code_ip_limited`, `code_wrong`, `code_locked`, `code_brake`
    - `link_invalid`
    - `write_limited`
    - `signout_everywhere`, `account_deleted`
- API errors log the route pattern, such as `DELETE /api/lists/{list}/shares/{email}`, instead of the path, so a share removal's address stays out of the log.

### Per-user write limit (item 10)

- Every API request other than `GET` counts against a token bucket per user: 120 at once, refilling at 120 a minute. Past it, the API answers 429 and logs `write_limited`, at most once a minute for each user.
- Edits save after a short pause in typing, so a person stays far under 2 writes a second. The sync code already retries a 429.

### Wrong-code brake (item 8)

- The email budget already bounds code guessing: at most 70 sign-in requests a day, with 5 tries each, is 350 guesses a day across lister. The brake caps how fast those come.
- Code tries on requests from browsers that aren't known devices take a token from one site-wide bucket: 50 at once, refilling over an hour. A try takes its token before the code is checked, so tries sent at the same moment can't all pass, and a right code gives the token back. When it's empty, codes from those browsers pause for everyone, the code page says to use the link in the email, and each refused try logs `code_brake`. Links keep working.
- The bucket lives in memory, so a restart refills it.

### Known devices (item 7, D106)

- An attacker can request 10 sign-ins for someone's address, which uses up the address's emails for a day, or enter 10 wrong codes on requests they started, which pauses its codes for a day.
- When a browser signs in, it gets a `__Host-lister_device` cookie: a 256-bit token, stored as a SHA-256 hash with the address, `HttpOnly`, for a year. A new sign-in replaces the browser's old token, so signing in often on one browser doesn't push out others. An address keeps at most its 10 newest devices.
- A sign-in request from a browser whose device cookie matches the address is marked `known`. Known and unknown requests count against separate per-address allowances: 5 per 15 minutes and 10 a day each, and 10 wrong codes a day each. The site-wide budget counts both. Known requests skip the wrong-code brake.
- An attacker can't get the cookie, so they can't use up the owner's allowance on a browser that has signed in before. A brand-new device can still be locked out for a day.

### Expired code (sign-in page)

- The pending-request cookie now lasts a day instead of 15 minutes, so the code page can tell an expired request from none at all.
- When the request has expired, the code page shows the sign-in form with "That code expired. Request a new one." and the address filled in. When its code or link was already used, such as on another device, it says "That sign-in was already used. To sign in here, request a new code." Without the cookie, the sign-in form stays blank, as before.

### Sign out everywhere and delete my account (item 16)

- The index's footer gains **Sign out everywhere** and **Delete account**, both quiet buttons beside **Sign out**.
- **Sign out everywhere** (`POST /signout/all`) deletes all the user's sessions and known devices, and closes their open sign-in requests so a code someone else holds stops working. Then it shows the sign-in page.
- **Delete account** opens `/account/delete`, which says what goes: "This deletes your N lists and everything in them, including lists you've shared. You'll also lose access to M lists shared with you. This can't be undone." The second sentence appears only when M isn't 0. A danger button, **Delete my account**, posts to `/account/delete`. A second post, from a double click, also lands on the sign-in page.
- Deleting removes the user, their sessions, devices, opt-out tokens, their lists with items and shares, and shares to their address. Their checks on others' lists stay, with no checker. An invite block stays, because turning invites off was the person's choice about their address, not their account.
- Rows that daily limits count stay until they age out in a day, so deleting and signing up again can't reset the sign-in and invite caps: the address's sign-in requests, and the invites they sent, which lose their owner.
- Signing in again later creates a new, empty account.

## Deploy

1. Set the log key once: `fly secrets set --app uselister LISTER_LOG_KEY=$(openssl rand -hex 32)`. Keep a copy somewhere private, to check a hash against an address later.
2. Deploy: `DOCKER_HOST=unix://$HOME/.colima/default/docker.sock fly deploy --local-only`. The seventh migration runs at start.
3. Check: `curl -sI https://uselister.fly.dev/signin` answers 308 to `https://li.uselister.com/signin`, and `curl -s https://uselister.fly.dev/healthz` answers `ok`.

## Human test

1. Open `https://uselister.fly.dev/signin`. The browser lands on `https://li.uselister.com/signin`.
2. Open `https://li.uselister.com/static/` and `/static/xmas/`. Both answer "404 page not found".
3. Sign out. Request a sign-in, wait 16 minutes, then reload the code page. It shows "That code expired" with the address filled in.
4. Sign in on a phone and a laptop. On the laptop, select **Sign out everywhere**. On the phone, the next edit or refresh goes to the sign-in page.
5. Sign in with a spare address, create a list with an item, and share it with the owner's address. As the spare account, select **Delete account**, read the counts, and confirm. The sign-in page shows. As the owner, the shared list is gone from the index.
6. Run `fly logs --app uselister` and find the `security event` lines from steps 3 to 5, with no plain email address in them.

Record the result under "Results".

## Results

### Human test, 2026-11-27

- **Run by:** oiler
- **Result:** pass for steps 1 to 5, after setting `LISTER_LOG_KEY` and deploying. Step 6, reading the `security event` lines in `fly logs`, was skipped.
- **Found:** nothing reported.
- **Changed:** nothing.
- **Open:** step 6 is unchecked, so no one has yet seen in production that the log holds hashes and no plain addresses. `TestSecurityEventsHashAddresses` covers it in tests.

### Machine-led tests, 2026-11-27

- **Run by:** Claude
- **Result:** pass. `go vet`, `go test`, 36 `node --test` tests, and `tsc` are clean. Each new guard, and each fix from the review, was checked with a mutation that turned a named test red.
- **Found:** the agent review found two important bugs and six smaller ones. See `reviews/2026-11-27-code-review.md`.
- **Changed:** all eight are fixed.

## Close-out

- [x] Every file in this folder listed under "This folder", and the human test recorded under "Results"
- [x] The version added to `CHANGELOG.md`
- [x] The milestone's row and log entry added to `docs/history.md`
- [x] The milestone removed from `ROADMAP.md`, so the next milestone is first in its list
- Release branch, tag, and next-branch steps don't apply: the project works on `master` and doesn't tag releases yet.
