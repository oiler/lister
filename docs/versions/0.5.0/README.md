# v0.5.0: deploy

Created: 2026-11-27 07:55
Last modified: 2026-11-27 08:47

Milestone M6. Lister runs on the internet at `https://li.uselister.com`, on Fly.io, with Resend sending email, after a security review. It also takes the two backlog items marked for M6: per-IP limits behind a proxy, and an invite opt-out.

Rulings: D98 (Fly.io hosting, nightly backups to object storage), D99 (`uselister.com`), D100 (Resend, free tier). D101 (stay on the free tier with the M6 caps), D102 (`iad`, app `uselister`).

## This folder

| Path | What it is |
|---|---|
| `README.md` | This record |
| `reviews/2026-11-27-security-review.md` | The pre-deploy security review of the whole codebase, and where each finding went |
| `reviews/2026-11-27-code-review.md` | The agent review of this release's change, and what changed because of it |

## What the release changes

| Path | What it is |
|---|---|
| `internal/mail/` | The Resend sender, and the dev-mode log sender that moved out of `main.go` |
| `internal/auth/` | `Mailer` takes an `Email` with headers. A daily cap per address, and a site-wide daily budget for sign-in emails |
| `internal/lists/` | A site-wide daily cap on invites, 10,000 items per user, and invite opt-out |
| `internal/store/` | A fifth migration: `invite_blocks` and `optout_tokens` |
| `internal/web/` | Token-bucket limits, the client IP from the proxy's header, `/healthz`, `/invites/stop`, and the stop link in invite emails |
| `cmd/lister/` | Production configuration, checked at start, and graceful shutdown |
| `Dockerfile`, `.dockerignore`, `fly.toml`, `deploy/` | The image, the Fly app, and Litestream backups |

## Design

### Configuration

| Setting | Dev | Production |
|---|---|---|
| `LISTER_DEV` | `1` | unset. Refused when `FLY_APP_NAME` is set |
| `LISTER_ADDR` | `127.0.0.1:8080` | `0.0.0.0:8080`, set by the image |
| `LISTER_DB` | `lister.db` | `/data/lister.db`, on the volume |
| `LISTER_BASE_URL` | `http://localhost:8080` | `https://li.uselister.com`. Must be an https origin, or the service won't start |
| `LISTER_RESEND_API_KEY` | unused | A Fly secret. Required |
| `LISTER_MAIL_FROM` | unused | `lister <signin@uselister.com>`. Required |
| `LISTER_CLIENT_IP_HEADER` | unset | `Fly-Client-IP`. Set only behind Fly's proxy, which overwrites it |

### Email

- `internal/mail.Resend` posts to Resend's `/emails` API with a plain-text body only, so nothing in an email is ever markup.
- The client gives up after 8 seconds; the server's write timeout rose to 15 seconds to cover it.
- An error names Resend's status and error name only. It never holds the key, the body, or Resend's message, which can echo the recipient.
- A newline in the recipient, subject, or `LISTER_MAIL_FROM` is refused.

### Email budget

Resend's free tier allows 100 emails a day. Without a site-wide cap, one IP could spend it in about an hour, and then nobody could sign in.

| Limit | Value |
|---|---|
| Sign-in emails, site-wide | 70 a day |
| Invite emails, site-wide | 25 a day |
| Sign-in emails per address | 5 per 15 minutes, and 10 a day |
| Invites per owner | 20 a day, down from 30, so it stays under the site-wide cap |
| Sign-in requests per IP | 10 at once, refilling over 6 hours: at most 40 a day |
| Code attempts per IP | 10 at once, refilling over 15 minutes |

- When the sign-in budget is spent, the sign-in page says to try again tomorrow, and each refused request logs a warning. Past the invite cap, a share still works and the owner sees the existing "No invite was sent" note.
- The budget protects the quota, not availability: an attacker with a few IPs can still spend the day's sign-ins. Signed-in people stay signed in for 30 days. D101 asks whether to move to Resend's paid tier.

### Per-IP limits

- `LISTER_CLIENT_IP_HEADER` names the header to trust. On Fly, `Fly-Client-IP` is set by the proxy and can't be forged by the client. A missing or malformed value shares one bucket named `unknown`.
- IPv6 addresses count by their /64, because one subscriber usually holds a whole /64.
- A token bucket replaces the fixed window, so a burst across a window boundary can't double the limit. Idle buckets are swept each minute, and past 100,000 keys new ones are refused.

### Storage

- 10,000 items per user, across their lists, so one account can't fill the 1 GB volume. At 4 KB an item, that's 40 MB.

### Invite opt-out

- Every invite email ends with a stop-invites link and carries `List-Unsubscribe` and `List-Unsubscribe-Post: List-Unsubscribe=One-Click` headers, so mail apps show an unsubscribe button.
- The link holds a 256-bit token, stored as a SHA-256 hash, that works for a year.
- `GET /invites/stop` names the address and shows a button, because email scanners open links. `POST /invites/stop` blocks invites to the address. A mail app's one-click POST carries the token in the URL, with no `Origin`, which Go's cross-origin check allows.
- A blocked address still gets shares, and can open them by signing in. It just gets no more invite emails. There's no way to turn invites back on yet.

### Hosting

- **Image:** a static Go build on Alpine, with Litestream 0.5.18 copied in. The entrypoint gives the volume to an unprivileged `lister` user and runs everything as that user.
- **Fly app:** `uselister`, in `iad`, one `shared-cpu-1x` machine with 256 MB and a 1 GB volume at `/data`. `force_https`, request concurrency limits of 100 soft and 200 hard, and a health check on `/healthz`, which pings the database. The machine suspends when idle and wakes on the next request.
- **Never a second machine.** SQLite lives on one volume, so `fly scale count` must stay at 1.
- **Graceful shutdown:** on a deploy or restart, Fly sends SIGTERM and waits up to 60 seconds. The service stops taking requests and waits up to 20 seconds for those in flight, then Litestream sends its last changes to the bucket.
- **Image user:** `lister`, with a fixed UID and GID of 10001, so a rebuilt image can still open the files on the volume.

### Backups

- D98 asked for nightly backups to object storage. Litestream does more: it streams every change to a private Tigris bucket within seconds, and takes a full snapshot nightly, kept for 14 days.
- On a new, empty volume, the entrypoint restores the latest backup before starting, so losing the volume loses at most a few seconds of edits.
- On Fly, the entrypoint refuses to start without `BUCKET_NAME`, because a fresh database made before the bucket exists would make the later restore skip. `LISTER_NO_BACKUPS=1` overrides this, for a test only.
- Fly also snapshots the volume daily and keeps 5 days, as a second copy.

## Deploy

Each step needs the owner's accounts. Steps 1 to 3 are one-time.

1. **Resend:** add the domain `uselister.com`, and add the DNS records Resend shows (DKIM, SPF on the `send` subdomain, and the MX for bounces). Add a DMARC record, `_dmarc.uselister.com TXT "v=DMARC1; p=none; rua=mailto:<owner's address>"`, and move to `p=quarantine` once mail flows. Create an API key with sending access only.
2. **Fly app and storage:**

    ```sh
    fly apps create uselister
    fly volumes create lister_data --app uselister --region iad --size 1
    fly storage create --app uselister --name uselister-backups
    fly secrets set --app uselister LISTER_RESEND_API_KEY=re_...
    ```

    `fly storage create` makes a private Tigris bucket and sets `BUCKET_NAME`, `AWS_ENDPOINT_URL_S3`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, and `AWS_REGION` as secrets.
3. **Address:** `fly certs add li.uselister.com --app uselister`, then add the DNS records it prints, a CNAME to `uselister.fly.dev` or the A and AAAA records.
4. **Deploy:** `fly deploy`. On 2026-11-27, Fly's remote builder failed to push the image with a 403, so the first deploy built locally: `DOCKER_HOST=unix://$HOME/.colima/default/docker.sock fly deploy --local-only`. flyctl doesn't follow Docker's active context, so it needs `DOCKER_HOST` set for Colima. Then `fly logs` shows Litestream starting and `listening`, and `curl https://li.uselister.com/healthz` answers `ok`.
5. **Alerts:** in Fly's dashboard, add an alert on the volume's disk use above 80%. Watch the log for `daily sign-in email budget spent`, and Resend's dashboard for the bounce rate.

## Human test

1. On a phone, on mobile data, open `https://li.uselister.com`. The sign-in page loads over HTTPS with no warning.
2. Sign in with the owner's address. The email arrives within a minute, from `signin@uselister.com`, not in spam. The code works.
3. Sign out, and sign in again with the link from a new email. It shows the confirm button, then the index.
4. Create a grocery list with three items. On a laptop, sign in as the owner and open it. Edits on either device reach the other within seconds.
5. Share the list with a second person's address. Their invite arrives, with the stop-invites link at the end. They sign in from the invite on their phone and check an item. The owner sees it on refresh.
6. In the second person's mail app, the invite shows an unsubscribe option. Don't use it yet.
7. On a computer, open the stop link from a test invite to a spare address, and select **Stop invites**. Share another list with that address: the owner sees "No invite was sent".
8. Run `fly ssh console --app uselister -C "litestream ltx -config /etc/litestream.yml /data/lister.db"`, or look in the Tigris bucket, and see recent backup files.
9. Run the v1 check from `ROADMAP.md`: a real grocery trip and a real wishlist with one other person, with no lost edits.

Record the result under "Results".

## Results

### Human test, 2026-11-27

- **Run by:** oiler
- **Result:** pass. The owner confirmed steps 1 to 9 at `https://li.uselister.com`, including the v1 check in step 9. Step 8's Litestream listing showed every change from 13:40 to 13:45 UTC, transactions 6 to 22, reaching the bucket within seconds.
- **Found:**
    - Chrome showed a "Dangerous site" warning for `li.uselister.com`. It comes from Google Safe Browsing, likely flagging a new domain with an email sign-in, not from the certificate. The owner is requesting a review through Google Search Console.
    - The certificate took a few minutes to issue after DNS was added, and the site refused TLS connections until then.
    - DNS uses Cloudflare in DNS-only mode, because its proxy would hide the client's IP from the per-IP limits.
- **Changed:** nothing in code.

### Deploy, 2026-11-27

- **Run by:** Claude, with the owner's Fly account; the owner set the Resend key and DNS.
- **Result:** the machine runs in `iad`. `https://uselister.fly.dev/healthz` answers 200 with HSTS and the CSP. The log shows Litestream replicating to `uselister-backups` and its first snapshot, and lister listening in production mode with base `https://li.uselister.com`.
- **Addresses:** shared IPv4 `66.241.125.16`, dedicated IPv6 `2a09:8280:1::228:94c5:0`.

### Machine-led tests, 2026-11-27

- **Run by:** Claude
- **Result:** pass. `go vet`, `go test`, 28 `node --test` sync tests, and `tsc` are clean. The image builds, starts as the `lister` user in production mode, answers `/healthz` with the security headers, and Litestream 0.5.18 parses its config. `govulncheck` wasn't run: the session's permissions blocked downloading it.
- **Found:** the security review found six items to fix before going public. The code review of the change found two deploy bugs, Fly's 5-second kill timeout and an unpinned UID, and several smaller items.
- **Changed:** all six security items are fixed, except the DNS records and the disk alert, which are deploy steps. The code review's fixes are listed in its file.

## Close-out

- [x] Every file in this folder listed under "This folder", and the human test recorded under "Results"
- [x] The version added to `CHANGELOG.md`
- [x] The milestone's row and log entry added to `docs/history.md`
- [x] The milestone removed from `ROADMAP.md`. No milestone follows: M6 was v1's last.
- Release branch, tag, and next-branch steps don't apply: the project works on `master` and doesn't tag releases yet.
