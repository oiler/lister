# v0.1.0: sign in

Created: 2026-11-26 12:32

Milestone M1. A user signs in with an email link or a one-time code, and signs out.

## What the release changes

| Path | What it is |
|---|---|
| `cmd/lister/` | The service's entry point and configuration |
| `internal/store/` | Opens SQLite and applies the schema |
| `internal/auth/` | Sign-in requests, codes, links, and sessions |
| `internal/web/` | HTTP handlers, pages, and security headers |

## Design

### Sign-in flow

1. The user submits an email address on `/signin`.
2. The service creates a sign-in request and sends one email that holds a link and a six-digit code. Both expire after 15 minutes, and using either one uses up the request.
3. The browser redirects to `GET /signin/code`, which shows the code form. An HttpOnly cookie holds the request's ID, so the code works only in the browser that asked for it. The redirect lets a phone reload the tab without sending a second code.
4. The link works on any device. `GET /signin/link` names the account it signs in to and shows a confirm button that posts the token, because email scanners open links and would otherwise use up the token.
5. A wrong code redirects back to the code form with a message, so a reload doesn't resubmit it. A correct code or link creates a session, revokes the browser's previous session, and sets the session cookie.
6. `POST /signout` deletes the session and clears the cookie.

### Security

- **Secrets at rest:** the link token, the code, and the session token are stored as SHA-256 hashes, never in plain text.
- **Randomness:** tokens are 32 random bytes from `crypto/rand`. Codes are uniform over 000000 to 999999.
- **Guessing:**
    - A request allows five wrong codes.
    - An email address allows 10 wrong codes per day across all its requests. After that, the code page says to use the link. D95 asks whether to keep this cap.
    - An email address allows five requests per 15 minutes. An IP address allows 20 requests and 10 code attempts per 15 minutes.
- **Single use and limits under load:** each request and verification runs in one transaction on SQLite's single connection, so parallel requests can't exceed a limit or use a request twice.
- **No account discovery:** every valid email address gets the same response. The first successful sign-in creates the account.
- **Cookies:** `HttpOnly` and `SameSite=Lax`. Outside dev mode, they're also `Secure` and use the `__Host-` prefix. Sessions last 30 days.
- **Request size:** bodies over 4 KB are rejected.
- **Cross-site requests:** Go's `http.CrossOriginProtection` rejects cross-origin POSTs.
- **Headers:** a strict Content Security Policy, `frame-ancestors 'none'`, `nosniff`, and `Referrer-Policy: no-referrer` so the link token doesn't leak. HSTS outside dev mode.
- **Email:** dev mode writes emails to the log. Outside dev mode, the service refuses to start until M6 adds a real mail provider.

### Configuration

| Variable | Default | Purpose |
|---|---|---|
| `LISTER_ADDR` | `127.0.0.1:8080` | Address to listen on |
| `LISTER_DB` | `lister.db` | SQLite file |
| `LISTER_BASE_URL` | `http://localhost:8080` | Origin used in sign-in links |
| `LISTER_DEV` | unset | `1` turns on dev mode |

## Human test

1. Run `LISTER_DEV=1 go run ./cmd/lister`, and open `http://localhost:8080`. The sign-in page appears.
2. Enter your email address. The code form appears, and the log shows the email with a link and a code.
3. Enter the code. The home page shows your email address.
4. Select **Sign out**. The sign-in page appears, and going back to `/` doesn't sign you in.
5. Sign in again, and open the link from the log in a private window. Select **Sign in**. The private window shows the home page.
6. In the first window, enter that request's code. It fails, because the link used it up.

Record the result under "Results".

## Results

### Human test, 2026-11-26

- **Run by:** oiler
- **Result:** pass. Sign-in worked. The owner reported the result in one line, so steps 4 to 6 weren't confirmed one by one.
- **Found:** nothing.
- **Changed:** nothing.

### Machine-led tests, 2026-11-26

- **Run by:** Claude
- **Result:** pass. `go vet` and `go test -race` are clean. Every security check has a mutation that turns its named test red.
- **Found:** an agent review found two medium security issues and a phone usability bug, and later found that a stranger can lock an address out of codes.
- **Changed:** fixed in `759c39e`. D95 asks whether to keep the daily cap on wrong codes.

## Close-out

- [x] Every file in this folder listed under "This folder", and the human test recorded under "Results"
- [x] The version added to `CHANGELOG.md`
- [x] The milestone's row and log entry added to `docs/history.md`
- [x] The milestone removed from `ROADMAP.md`, so the next milestone is first in its list
- Release branch, tag, and next-branch steps don't apply: the project works on `master` and doesn't tag releases yet.
