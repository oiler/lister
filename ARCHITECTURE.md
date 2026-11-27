# Architecture

How lister is built, and why.

## Shape

Lister is one service that serves three interfaces from one SQLite database:

- **Browser app:** a progressive web app that runs in any browser and installs to a phone's home screen. No app store in v1.
- **HTTP API:** a documented JSON API that the browser app uses.
- **MCP server, after v1:** a Model Context Protocol server on the same service, built on the API, so agents can read and change lists with the permissions of the person they act for. It's the first item in `BACKLOG.md`.

## Stack

- **Service: Go.** The service builds as one small program with few dependencies, which keeps it lightweight and limits what needs securing. The official Go MCP SDK will provide the MCP server.
- **Database: SQLite.** One file, stored next to the service. The service holds the authoritative copy of every list.
- **Browser app: plain JavaScript with JSDoc types.** Browsers run the files as written, with no build step. `tsc --checkJs --noEmit` checks the types in tests and before commits.

## Why not the alternatives

- **Django:** heavier than lister needs.
- **Files on the device with paid sync:** closest to the Obsidian model, but it needs an iOS and Android app wrapper and makes sharing harder. A Markdown export keeps the direction.
- **TypeScript in the browser:** it requires a build step. JSDoc types give most of the safety without one.
- **TypeScript or Python for the service:** each would pull in more packages. Python is the language the owner reads best, which was the main case for it.

## Sync

- A user's own edits appear in the browser at once and save in the background. They reach the user's other devices within seconds.
- Changes from shared users appear when the list refreshes. It refreshes every few seconds and when the user returns to the tab.

## Hosting and email

- **Hosting:** Fly.io, with one machine and a 1 GB volume for the SQLite file, plus nightly backups of the database to object storage (D98).
- **Email:** Resend, on its free tier, which allows 3,000 emails a month and 100 a day (D100). The mail sender is one small piece of code, so switching providers later is cheap.

## Addresses

- **App:** `https://li.uselister.com`, which is `LISTER_BASE_URL` in production. Sign-in links and invite emails point here. The `li` subdomain is a nod to the HTML list-item element.
- **Domain root:** `uselister.com` is kept for a marketing site, which runs separately from the app.
- **Cookies stay on the app's host.** Outside dev mode, cookies use the `__Host-` prefix, so the browser keeps them on `li.uselister.com`, the marketing site can't read them, and no other subdomain can set them.
- **HSTS from the app covers only `li.uselister.com` and anything under it.** The domain root sets its own HSTS when the marketing site goes live.

## Agents, after v1

- Agents sign in with OAuth, as the MCP spec requires. The email link-and-code sign-in is the login page for that flow.
- An agent token carries the permissions of the person who granted it.
