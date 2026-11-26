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
3. The browser shows a code form. An HttpOnly cookie holds the request's ID, so the code works only in the browser that asked for it.
4. The link works on any device. `GET /signin/link` shows a confirm button that posts the token, because email scanners open links and would otherwise use up the token.
5. A correct code or link creates a session and sets the session cookie.
6. `POST /signout` deletes the session and clears the cookie.

### Security

- **Secrets at rest:** the link token, the code, and the session token are stored as SHA-256 hashes, never in plain text.
- **Randomness:** tokens are 32 random bytes from `crypto/rand`. Codes are uniform over 000000 to 999999.
- **Guessing:** a request allows five code attempts. An email address allows five requests per 15 minutes, and an IP address allows 20.
- **Single use:** an update that succeeds only while the request is unused consumes it, so two requests racing can't both sign in.
- **No account discovery:** every valid email address gets the same response. The first successful sign-in creates the account.
- **Cookies:** `HttpOnly`, `SameSite=Lax`, and `Secure` outside dev mode. Sessions last 30 days.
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
