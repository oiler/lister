# Pre-deploy security review

Created: 2026-11-27 07:50

An agent (Opus 5.5, with the `web-security` skill) read the whole codebase at `101ad03` before M6, for running on the public internet behind Fly.io's proxy with Resend for email. Read-only; it didn't run the tests.

## Verdict

The core is sound: access control, CSRF, XSS, SQL injection, and sessions. Six items had to be fixed before going public. Most came from running behind a proxy, Resend's 100-emails-a-day free tier, and the 1 GB volume.

## Must fix before going public

1. **Every client gets the proxy's IP** (`internal/web/web.go`, `clientIP`).
    - Behind Fly, one person could hold the sign-in button and lock everyone out.
    - Fixed in M6: `LISTER_CLIENT_IP_HEADER=Fly-Client-IP`, with IPv6 keyed by /64.
2. **No site-wide email budget** (`internal/web/web.go`, `internal/auth/auth.go`).
    - One IP could send about 1,900 sign-in emails a day, spending Resend's quota in about an hour. After that, nobody could sign in. It also allowed 480 sign-in emails a day to one victim.
    - Fixed in M6: sign-ins capped at 70 a day site-wide and 10 a day per address, invites at 25 a day site-wide, and 10 sign-in requests per IP refilling over 6 hours.
3. **One user can fill the 1 GB volume** (`internal/lists/lists.go`).
    - 500 lists of 1,000 items of up to 4 KB is about 2 GB for one account.
    - Fixed in M6: 10,000 items per user. A disk-usage alert is still to set up.
4. **Unsafe production defaults** (`cmd/lister/main.go`).
    - `LISTER_ADDR` defaulted to loopback, and a missing `LISTER_BASE_URL` would put localhost links in every email.
    - Fixed in M6: outside dev mode, the service refuses to start without an https origin. The image sets `LISTER_ADDR=0.0.0.0:8080`.
5. **`LISTER_DEV=1` in production would be a full compromise** (`cmd/lister/main.go`).
    - Dev mode writes sign-in codes to the log and drops `Secure` cookies and HSTS.
    - Fixed in M6: dev mode is refused when `FLY_APP_NAME` is set.
6. **Resend sender, to build safely.**
    - A client timeout under the handler's write timeout, a `text` body only, and no API key or recipient in error logs. SPF, DKIM, and DMARC for the sending domain.
    - Fixed in M6, except DNS records, which are a deploy step.

## Lower priority

| # | Finding | Where it went |
|---|---|---|
| 7 | An attacker can pause codes for a victim's address for a day, and keep the victim from getting sign-in emails | Backlog |
| 8 | Distributed code guessing across many IPs and addresses | Backlog (existing item) |
| 9 | Invite emails as a phishing carrier: the owner's address shows first | Fixed in M6 by the site-wide invite cap and the stop-invites link |
| 10 | Writes have no per-user rate limit; one database connection | Concurrency limits in `fly.toml` in M6; per-user write limit to backlog |
| 11 | No graceful shutdown | Fixed in M6 |
| 12 | Copying a live SQLite file can corrupt the backup | Fixed in M6: Litestream to a private Tigris bucket |
| 13 | HTTP, and the app also answering at `<app>.fly.dev` | `force_https` in M6; host redirect to backlog |
| 14 | A hidden owner check still bumps the list's version | Accepted; documented in v0.4.0 |
| 15 | The fixed-window limiter allows double bursts | Fixed in M6: token bucket |
| 16 | No "sign out everywhere", no account deletion | Backlog |
| 17 | No security event logging; share-removal errors log an address in the path | Backlog |
| 18 | `/static/` lists its files | Backlog |
| 19 | Optional headers | `Cross-Origin-Opener-Policy` added in M6; `Permissions-Policy` to backlog |

## Checked and sound

- **Authorization:** every list method goes through `access` or `ownerOnly`, and strangers get 404. Shared people can only check existing items. Export, shares, options, and delete are owner-only.
- **Enumeration:** sign-in answers the same for any address; `invited` reflects limits, not accounts.
- **Tokens and codes:** 256-bit tokens stored as SHA-256 hashes, `crypto/rand` codes with constant-time compare, single use inside a transaction. The link page shows a button, which handles email scanners and login CSRF.
- **CSRF:** `http.CrossOriginProtection` on every route, JSON endpoints require `application/json`, and no GET changes state.
- **XSS and CSP:** `html/template` everywhere, no `innerHTML` in the JS, and a CSP with no inline script or style.
- **Input:** 16 KB bodies, strict JSON decoding, UUID checks, valid UTF-8 with no control characters, and rune limits.
- **SQL:** every query is parameterized.
- **Email headers:** fixed subjects and normalized recipients; Resend's JSON API removes header injection.
- **Errors:** generic responses, with details only in the server log.
- **Dependencies:** one direct dependency, `modernc.org/sqlite`. `govulncheck` wasn't run.
