# Architecture

How lister is built, and why.

## Shape

Lister is one service that serves three interfaces from one SQLite database:

- **Browser app:** a progressive web app that runs in any browser and installs to a phone's home screen. No app store in v1.
- **HTTP API:** a documented JSON API that the browser app uses.
- **MCP server:** a Model Context Protocol server at `/mcp` on the same service, so agents can read and change lists with the permissions of the person they act for. Its tools call the same `lists.Service` methods and access checks as the HTTP API.

## Stack

- **Service: Go.** The service builds as one small program with few dependencies, which keeps it lightweight and limits what needs securing. The official Go MCP SDK, `github.com/modelcontextprotocol/go-sdk`, provides the MCP server and checks bearer tokens.
- **Database: SQLite.** One file, stored next to the service. The service holds the authoritative copy of every list.
- **Browser app: plain JavaScript with JSDoc types.** Browsers run the files as written, with no build step. `tsc --checkJs --noEmit` checks the types in tests and before commits.

## Why not the alternatives

- **Django:** heavier than lister needs.
- **Files on the device with paid sync:** closest to the Obsidian model, but it needs an iOS and Android app wrapper and makes sharing harder. A Markdown export keeps the direction.
- **TypeScript in the browser:** it requires a build step. JSDoc types give most of the safety without one.
- **TypeScript or Python for the service:** each would pull in more packages. Python is the language the owner reads best, which was the main case for it.

## Sync

- A user's own edits appear in the browser at once and save in the background. They reach the user's other devices within seconds.
- Changes from shared users appear when the list refreshes. It refreshes every 3 seconds and when the user returns to the tab (D93). Live updates are in the backlog (D114).
- **Organizing the index:** tags, archive, and one pin belong to each person, not the list (D117, D118, D120), in `list_marks` and `list_tags`. A list is always in some view (**Active**, **Archived**, or **All**); only **Delete** removes it. Filters and sort are URL parameters rendered on the server.
- **Item order:** items sort by a real-number position. A new item or a move names the item it goes before, not a number, so two devices moving at once don't collide, and the server renumbers a list 1, 2, 3 when halving runs out of room. The browser computes the same position for an instant display.
- **The trash:** deleting an item sets its `deleted_at` instead of removing the row, so a restore puts it back as it was, check and place included. Every other query leaves trashed items out, including the item limits. An item that is empty or only spaces is deleted for good. Trashed items keep their places, and new items at the end go after them, so a restore lands between the same neighbors. An owner's trash holds at most 10,000 items; past that the oldest go. An hourly sweep removes items in the trash for more than 30 days, and reads leave those out even before the sweep. Deleting checked items and restoring are one request each, naming their items, so they cost one write and the browser's queue can tell a waiting delete from a waiting restore.
- **List styles:** a list shows checkboxes, bullets, or numbers, one of the owner's options. Bullet and number lists keep their items' checks unchanged, but the SQL that decides whether a person sees an item as checked requires the checkbox style, so the list, export, the index's count, and deleting checked items all treat every item as unchecked. Switching back shows the checks again.
- **Export all:** one request builds a zip in memory, then sends it, so a failure is an error and not a broken file. Each list goes through the same Markdown writer as a single export, read as the caller sees it, so a shared list keeps the checks its owner hides. Names come from titles, with a number added when two match ignoring case, as macOS and Windows file systems do.
- **Who changes items:** the owner, and shared people on a list whose owner turned on collab (D115). Everyone else who can see a list only checks items off. Items anyone adds count against the owner's limits.

## Hosting and email

- **Hosting:** Fly.io, with one machine and a 1 GB volume for the SQLite file (D98). SQLite lives on one volume, so there's never a second machine.
- **Backups:** Litestream streams every change to a private Tigris bucket and takes a nightly snapshot, kept for 14 days. This goes beyond D98's nightly backups. A new, empty volume restores from the bucket at start.
- **Email:** Resend, on its free tier, which allows 3,000 emails a month and 100 a day (D100). The sender is `internal/mail`, one small piece of code, so switching providers later is cheap. Site-wide daily caps keep sign-ins and invites inside the quota, with room kept for sign-ins.
- **Sign-in email alert:** when sign-in emails in the last 24 hours reach 50 of their 70, lister logs `signin_budget_warning` and emails `LISTER_ALERT_EMAIL`, a Fly secret, at most once a day. The last alert's time is kept in memory, so a restart may send one more. Unset, it only logs.
- **Security events:** rate-limit hits, wrong codes, code lockouts, and other sign-in failures log one `security event` line each. Email and IP addresses in them are HMAC-SHA-256 hashes keyed by `LISTER_LOG_KEY`, a Fly secret, so the log holds no plain addresses.
- **Behind a proxy:** Fly's proxy terminates TLS. Per-IP limits read the client's address from `Fly-Client-IP`, which the proxy sets, and only when `LISTER_CLIENT_IP_HEADER` says to.

## Addresses

- **App:** `https://li.uselister.com`, which is `LISTER_BASE_URL` in production. Sign-in links and invite emails point here. The `li` subdomain is a nod to the HTML list-item element.
- **One host:** outside dev mode, a request for any other host, such as `uselister.fly.dev`, redirects to the same path on `LISTER_BASE_URL`'s host. Fly's health check on `/healthz` is exempt.
- **Domain root:** `uselister.com` is the marketing site, static files in `site/public/` served by Cloudflare as a Worker with static assets and no script (v0.17.0). It runs and deploys separately from the app. Its `_headers` file sets its HSTS and a CSP that allows only its own styles and images.
- **The one cross-origin post:** the site's closing form posts an address to `POST /signin` on the app. Go's cross-origin protection refuses posts from other origins, so the app trusts `LISTER_SITE_ORIGIN`, set in `fly.toml`, for that route only. Sign-in takes no session, so the post can't act as anyone, and its limits still apply.
- **Cookies stay on the app's host.** Outside dev mode, cookies use the `__Host-` prefix, so the browser keeps them on `li.uselister.com`, the marketing site can't read them, and no other subdomain can set them.
- **HSTS from the app covers only `li.uselister.com` and anything under it.** The domain root sets its own, without `includeSubDomains`, so neither changes the other.

## Agents

- **OAuth:** lister is its own OAuth 2.1 authorization server, in `internal/oauth`, and the MCP endpoint is its one protected resource. Clients such as Claude register themselves (RFC 7591) and are all public, so PKCE with S256 protects every code. The metadata is at `/.well-known/oauth-authorization-server` and `/.well-known/oauth-protected-resource/mcp`.
- **Login:** the email link-and-code sign-in is the login page. A person who isn't signed in signs in, then returns to the consent page, which names the app and where it sends them back.
- **Sessions:** a browser session lasts 30 days from its last use. A signed-in `GET` moves the expiry forward at most once a day and sends the cookie again; `POST`s don't, so signing out never gets a fresh cookie.
- **Tokens:** opaque, stored as SHA-256 hashes, like sessions. Access tokens last an hour. Refresh tokens last 30 days from their last use, and each use replaces the refresh token; a replaced one coming back more than 30 seconds later revokes the connection. `/mcp` takes bearer tokens only, never the session cookie.
- **Permissions:** a token acts as the person who granted it, through the same access checks as the browser. The tools read lists, create lists, add and edit items, rename lists, and check items off, wherever the person could in the browser; they don't remove items, delete lists, or share (D111, D116). Agent writes share the person's write limit with the browser.
- **Revoking:** the **Account** page (`GET /account`) disconnects one agent; `GET /agents`, the page it replaced, redirects there. **Sign out everywhere** and **Delete account** disconnect them all.
