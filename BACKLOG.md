# Backlog

Everything not promised yet.

## Items

- **WebMCP:** expose the browser app's actions to agents in the browser through WebMCP, once browsers support it without a flag.
- **App store wrapper:** wrap the browser app for app stores, if browser installation proves too limited.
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
- **Agent edits:** add `rename_list` and `edit_item` tools, which D111 left out of v0.9.0. The owner asked Claude to rename a list during the v0.9.0 human test. Both are reversible; deleting and sharing stay out.
