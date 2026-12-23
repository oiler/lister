# Backlog

Everything not promised yet.

## Items

- **Legal pad mode:** a list look like Christmas mode, from where lister came from: a yellow legal pad, one to-do per line, crossed off with a pen (D150).
    - The page turns legal-pad yellow, item dividers become pale blue rules, and a thin red margin line runs beside the checkboxes. The navy pen strikethrough stays.
    - Either a list option beside Christmas mode or an easter egg; decide when it's planned. Mockups: the "Two more directions" section of the [brand directions page](https://claude.ai/artifact/FY7Gfrou7LFjNyQU6GsZ1d).
- **WebMCP:** expose the browser app's actions to agents in the browser through WebMCP, once browsers support it without a flag.
- **Offline use:** edit lists without a connection, and sync when it returns. In M17's testing, an item added offline just before leaving the page was lost after the browser's offline warning, as expected today.
- **Check per-IP limits against real traffic:** phone carriers share one IP among many users. M6 allows 10 sign-in requests per IP refilling over 6 hours; watch for real people hitting it.
- **International email addresses:** accept non-ASCII addresses safely, which sign-in and sharing reject.
- **Custom list address:** let the owner choose a readable slug for a list's URL instead of its ID. Access checks stay the same; old links must keep working.
- **Account colors:** let a user pick custom colors that apply to all their lists.
- **Client ID metadata documents:** accept OAuth clients identified by a metadata URL, which Claude's connector dialog now recommends as "Use Claude's published identity" and Claude Code always uses. Not needed yet (D113): on 2026-11-28 both connected by falling back to lister's automatic registration. Why it's here: the MCP spec now treats registration as the older option, and Claude's docs say Claude only "normally" falls back. If new connections start failing with "doesn't recognize the app", build this, then rerun v0.9.0 human test steps 12 and 13. Needs a careful server-side fetch, so it guards against requests to internal addresses.
- **Browser-based MCP clients:** send CORS headers on `/mcp` and the token endpoint, so a client running in a web page, such as the MCP Inspector, can connect.
- **Check OAuth limits against real traffic:** Claude registers and refreshes from servers many people share. v0.9.0 allows 20 registrations per IP refilling over an hour and 60 token requests per IP refilling over a minute.
- **IPv6 loopback redirects for agents:** let desktop MCP clients register `http://[::1]` return addresses, which v0.9.0 refuses because CSP's `form-action` can't name an IPv6 address. Fix with a short "Returning you to the app" page after **Allow**, which form-action doesn't cover; never by allowing any `http:` address in form-action. Only worth doing if a client needs it.
- **Native apps:** lister as an app on iPhone and Android, mainly so people can share to it from the phone's share sheet. D206 deferred sharing from a phone to this item, because on iOS only a native app can be a share target. The owner's ideas list also has "mobile app", which this covers.
    - **Share to lister:** while browsing, such as on Twitter, share a link from the share sheet into a list to look into later. A setting picks the default list that shares go to, and the share screen also offers a new list. The item is the shared page's title and link; items already open links (v0.6.0).
    - **iOS:** Safari doesn't support share targets (WebKit bug 194593, open since 2019), so iOS needs a native app with a share extension, or a wrapper such as PWABuilder or Capacitor.
    - **Cost:** app store review, signing, and developer accounts, plus either a wrapper around the web app or a second codebase. Needs its own discussion before it's defined.
    - **A smaller step first, optional:** on Android, the installed web app can be a share target through the manifest's `share_target` and one endpoint, with no app store. It could ship on its own before native apps. An Apple Shortcut that posts to lister is a similar stopgap for iOS, but needs a personal access token lister doesn't have yet.
- **Marketing page:** one page at `uselister.com` saying what lister is, with a link to the app. It runs separately from the app, as `ARCHITECTURE.md` reserves, and sets its own HSTS when it goes live.
    - Hosting, chosen for now: Cloudflare. DNS is already there, so the root domain needs no nameserver move, and its `_headers` file sets HSTS and the CSP. GitHub Pages can't send custom headers, and Fly would be a second app to maintain. Re-evaluate when planning starts, including whether Cloudflare's Pages or Workers with static assets fits better then.
    - Built as plain HTML and CSS in a `site/` folder in this repo, with no build step, like the app.
- **Lister logo on the marketing page:** v0.16.1 made the B mark (D202) and the `<lister>` logo (D203) for the app; `scripts/mark.py` draws them. The marketing page still needs them at its own sizes.
    - The owner and Claude design it together, starting from the owner's ideas.
- **MCP documentation:** a public page on the marketing site, built after the marketing page: how to connect Claude and Claude Code, what each tool does, and what agents can't do.
- **Scaling to different users:** to define in a longer discussion.
- **Open tabs to a list:** turn every open browser tab into a list, each item the page's title and link. From the owner's ideas list, 2026-12-01. A web page can't read the browser's tabs, so this needs a browser extension, which would be lister's first. It could post to the existing API or MCP server.
- **Pagination for the index:** show the index a page at a time once a person has many lists, with the filters and sort carried across pages. From the owner's ideas list, 2026-12-01. Not slow today: a person owns up to 500 lists.
- **Product analytics:** track how people use lister, and what they store, once it's open to people beyond the owner's circle. From the owner's ideas list, 2026-12-01. Belongs with **Scaling to different users**, and waits for it.
    - Decide what to measure first, such as weekly active people, lists made, and which features get used.
    - Options range from counts taken from lister's own database and logs to a third-party tool. A third-party tool needs a privacy policy and consent, and lists hold personal data such as wishlists.
- **Live updates:** show another person's changes as they happen, instead of on the next check. Moved out of M11 (D114): open lists already check every 3 seconds and when the tab returns, so this saves about 1.5 seconds on average, and it needs long-lived connections through Fly's proxy and the 15-second write timeout, plus polling kept as a fallback because iOS drops connections in the background. Revisit if collab lists feel slow in use.
- **Trash for lists:** keep a deleted list for a while, so it can be restored, like the item trash in M14 (D137). Bigger than the item trash: shared people would lose and regain access, and the empty-list sweep, **Delete list**, and account deletion all promise that deleting is permanent.
- **Full-text search, last:** find items by their text across all of a person's lists. The index's search, from v0.11.0, matches only titles. From the owner's ideas list, 2026-12-01. The owner placed it last.
    - Before building it, understand its cost and the business model, if lister is offered to others: SQLite's FTS5 index adds storage and write cost per item, and search may be a paid feature.
    - Add Gmail-style filters typed into search, such as `tag:groceries`, so a search can combine several tags with text. M17's index filters by one tag at a time through the **Tags** menu; this is how more than one comes later. From the owner, 2026-12-01.
- **List polling always downloads the list:** the list page polls with `If-None-Match: "v<version>"`, but the server's ETag also carries the pin, archive, and tags, so they never match and every poll returns 200. Send back the ETag the server gave instead. Found in M17.
- **Swipe actions on phones:** swipe a list on the index, or an item on a list, left or right for a quick action, such as delete or archive. The Account page lets each person choose what each direction does. From the owner's M17 testing, 2026-12-02. Needs care with the grip's drag and with scrolling.
- **Change your email address:** from the Account page, enter a new address; lister emails a confirmation link to it, and the change happens only when that link is opened before it expires. From the owner's M17 testing, 2026-12-02. Sign-in, shares, and invites are keyed by address, so the change has to carry lists shared with the old address, and the old address should get a notice.
- **Trust and privacy:** earn and keep people's trust by collecting little, saying plainly what lister keeps, and making it easy to leave. From a discussion with the owner, 2026-12-20. Do it before opening lister to people beyond the owner's circle.
    - **Privacy page:** what's stored; that the owner can technically read lists; who else handles the data (Fly.io, Tigris, and Resend); and how long deleted data stays in backups, which keep 14 days.
    - **Promises lister can keep:** no ads, no selling data, no training AI on lists, and notice with time to export if lister shuts down.
    - **Analytics that never look at content:** **Product analytics** says to track what people store. Settle that first, so it counts usage and never reads lists.
    - **Owner access and openness:** limit and record access to production data, and add a license and a security contact to the public repository, which has neither.
- **Encrypted lists, optional:** a list the browser encrypts before sending, so the server can't read it. An optional feature a person chooses for a list, not core to the product: ordinary lists stay the default and don't change. From the same discussion, 2026-12-20. Comes after **Trust and privacy**, and only if people ask for it.
    - **Keys:** an email link can't unlock encrypted data, so this needs a passphrase or a passkey, and a recovery key. Losing them all loses the list.
    - **What it limits:** sharing works only with people who have set up a key; agents can't read the list without being given its key; and anyone with the key could see hidden checks, so Christmas mode protects less.
    - **What to tell people:** the server still delivers the code that encrypts, so this protects against a leaked database, not against lister itself changing that code.
