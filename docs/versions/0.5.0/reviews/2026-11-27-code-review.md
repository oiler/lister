# Code review of the M6 change

Created: 2026-11-27 08:20

An agent (Opus 5.5, with the `web-security` skill) reviewed the uncommitted M6 change. Read-only. It ran `go vet` and `go test`, and checked the Litestream and Fly settings against their docs. No blocking security hole.

## Findings and outcomes

| # | Finding | Outcome |
|---|---|---|
| 1 | Fly's default 5-second kill timeout cuts off the 20-second shutdown and Litestream's last sync | Fixed: `kill_signal = "SIGTERM"`, `kill_timeout = 60` |
| 2 | `adduser -S` picks a UID that can shift between builds, and the entrypoint chowned only `/data` itself: a crash loop after a rebuild | Fixed: UID and GID 10001, and `chown -R` |
| 3 | Two IPs, or one IPv6 /48, can spend the 70 sign-in emails a day in minutes, and made-up addresses raise Resend's bounce rate | Accepted for the family test; D101. Watch the log and Resend's bounce rate |
| 4 | Past 100,000 limiter keys, every new client is refused until a sweep | Accepted: fails closed, and costs more than finding 3. Now tested |
| 5 | Two accounts can spend the 25 invites a day | Accepted: shares still work without the email. D101 |
| 6 | A send that times out after Resend accepted it cancels the invite row, so the budget under-counts | Accepted: rare, and can't pass Resend's own daily cap |
| 7 | Production could run without backups, and a later restore would skip | Fixed: the entrypoint refuses on Fly without `BUCKET_NAME` unless `LISTER_NO_BACKUPS=1` |
| 8 | Dropping `LISTER_CLIENT_IP_HEADER` on Fly puts everyone in one bucket | Fixed: required when `FLY_APP_NAME` is set |
| 9 | Nothing enforces one machine | Documented in the release record |
| 10 | The per-IP message said 15 minutes | Fixed: "Try again in an hour" |
| 11 | No way to undo an invite block | Backlog |
| 12 | Tests missed a spoofed header with no header configured, and the full limiter | Fixed: both tested |
