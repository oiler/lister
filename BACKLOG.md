# Backlog

Everything not promised yet.

## Items

- **WebMCP:** expose the browser app's actions to agents in the browser through WebMCP, once browsers support it without a flag.
- **Offline use:** edit lists without a connection, and sync when it returns.
- **Check per-IP limits against real traffic:** phone carriers share one IP among many users. M6 allows 10 sign-in requests per IP refilling over 6 hours; watch for real people hitting it.
- **"Checked" heading:** with "Move checked items to the end" on, which shipped in v0.4.0, show the checked items under a "Checked" heading.
- **International email addresses:** accept non-ASCII addresses safely, which sign-in and sharing reject.
- **Custom list address:** let the owner choose a readable slug for a list's URL instead of its ID. Access checks stay the same; old links must keep working.
- **Account colors:** let a user pick custom colors that apply to all their lists.
- **Client ID metadata documents:** accept OAuth clients identified by a metadata URL, which Claude's connector dialog now recommends as "Use Claude's published identity" and Claude Code always uses. Not needed yet (D113): on 2026-11-28 both connected by falling back to lister's automatic registration. Why it's here: the MCP spec now treats registration as the older option, and Claude's docs say Claude only "normally" falls back. If new connections start failing with "doesn't recognize the app", build this, then rerun v0.9.0 human test steps 12 and 13. Needs a careful server-side fetch, so it guards against requests to internal addresses.
- **Browser-based MCP clients:** send CORS headers on `/mcp` and the token endpoint, so a client running in a web page, such as the MCP Inspector, can connect.
- **Check OAuth limits against real traffic:** Claude registers and refreshes from servers many people share. v0.9.0 allows 20 registrations per IP refilling over an hour and 60 token requests per IP refilling over a minute.
- **IPv6 loopback redirects for agents:** let desktop MCP clients register `http://[::1]` return addresses, which v0.9.0 refuses because CSP's `form-action` can't name an IPv6 address. Fix with a short "Returning you to the app" page after **Allow**, which form-action doesn't cover; never by allowing any `http:` address in form-action. Only worth doing if a client needs it.
- **Share to lister from a phone:** while browsing, such as on Twitter, share a link from the phone's share sheet into a list to look into later. Replaces the earlier "App store wrapper" item, because this is the reason to build one. The owner's ideas list also has "mobile app", which this covers.
    - A setting picks the default list that shares go to. The share screen also offers a new list instead.
    - The item is the shared page's title and link. Items already open links (v0.6.0).
    - Android: an installed web app can be a share target through the manifest's `share_target`, so this needs no app store.
    - iOS: Safari doesn't support share targets (WebKit bug 194593, open since 2019), so iOS needs a native app with a share extension, or a wrapper such as PWABuilder. A cheaper first step could be an Apple Shortcut that posts to lister, which needs a personal access token lister doesn't have yet.
    - Needs a bigger discussion before it's defined further: Android first or both together, native app or wrapper, and the share setting's place.
- **List styles:** a list shows its items with checkboxes (the default), bullets, or numbers, set in the list's options.
    - Bullet and number lists have no checkboxes. Checks made before a switch are kept, hidden, and show again on switching back.
    - Bullet and number lists also hide the check options: the hide-checks options, Christmas mode, and **Move checked items to the end**.
    - The style applies for everyone who opens the list. Export writes `- text` or `1. text` to match.
    - Import sets the style from the Markdown: a checklist imports as checkboxes, a numbered list as numbers, and a plain bullet list as bullets. The owner can change it afterward in the list's options.
- **Export all lists:** download a zip with one Markdown file per list, in the same format as a single export.
    - A checkbox also includes lists shared with you, in their own folder, each as you see it, so hidden checks stay hidden.
    - File names come from list titles, as now, with a number added when two match.
    - The button sits next to **Delete account** in the lists page footer, as the way to take your data with you. It can move later.
- **Copy list as Markdown:** a button that copies the whole list, title and every item with its check, in the export's format, next to **Export as Markdown**.
- **Marketing page:** one page at `uselister.com` saying what lister is, with a link to the app. It runs separately from the app, as `ARCHITECTURE.md` reserves, and sets its own HSTS when it goes live.
    - Hosting, chosen for now: Cloudflare. DNS is already there, so the root domain needs no nameserver move, and its `_headers` file sets HSTS and the CSP. GitHub Pages can't send custom headers, and Fly would be a second app to maintain. Re-evaluate when planning starts, including whether Cloudflare's Pages or Workers with static assets fits better then.
    - Built as plain HTML and CSS in a `site/` folder in this repo, with no build step, like the app.
- **Lister logo:** a mark and wordmark for the marketing page and the app's top bar, which shows "lister" in plain text today. It extends the brand from the current icon, the blue check list.
    - The owner and Claude design it together, starting from the owner's ideas.
- **MCP documentation:** a public page on the marketing site, built after the marketing page: how to connect Claude and Claude Code, what each tool does, and what agents can't do.
- **Scaling to different users:** to define in a longer discussion.
- **Sessions that renew with use:** a sign-in lasts 30 days from signing in, even for someone who uses lister daily (`auth.SessionTTL`). Extend it on use, at most once a day so every request doesn't write, and send a fresh cookie with the new expiry. Keep **Sign out everywhere** ending them all. On iOS, the home screen app keeps its own cookies apart from Safari, so it signs in separately either way.
- **Delete all checked items:** one action that removes every checked item from a list, for clearing a grocery list after a trip. From the owner's ideas list, 2026-12-01.
    - For the owner, and shared people on a collab list.
    - `DESIGN.md` allows confirm dialogs only for deleting a list, so this needs either an exception or an **Undo** that brings the items back.
    - With hidden checks, it removes only the checks the person can see.
- **Open tabs to a list:** turn every open browser tab into a list, each item the page's title and link. From the owner's ideas list, 2026-12-01. A web page can't read the browser's tabs, so this needs a browser extension, which would be lister's first. It could post to the existing API or MCP server.
- **Pagination for the index:** show the index a page at a time once a person has many lists, with the filters and sort carried across pages. From the owner's ideas list, 2026-12-01. Not slow today: a person owns up to 500 lists.
- **Product analytics:** track how people use lister, and what they store, once it's open to people beyond the owner's circle. From the owner's ideas list, 2026-12-01. Belongs with **Scaling to different users**, and waits for it.
    - Decide what to measure first, such as weekly active people, lists made, and which features get used.
    - Options range from counts taken from lister's own database and logs to a third-party tool. A third-party tool needs a privacy policy and consent, and lists hold personal data such as wishlists.
- **Live updates:** show another person's changes as they happen, instead of on the next check. Moved out of M11 (D114): open lists already check every 3 seconds and when the tab returns, so this saves about 1.5 seconds on average, and it needs long-lived connections through Fly's proxy and the 15-second write timeout, plus polling kept as a fallback because iOS drops connections in the background. Revisit if collab lists feel slow in use.
- **Full-text search, last:** find items by their text across all of a person's lists. The index's search, from v0.11.0, matches only titles. From the owner's ideas list, 2026-12-01. The owner placed it last.
    - Before building it, understand its cost and the business model, if lister is offered to others: SQLite's FTS5 index adds storage and write cost per item, and search may be a paid feature.
