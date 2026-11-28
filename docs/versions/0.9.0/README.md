# v0.9.0: MCP server

Created: 2026-11-28 09:19
Last modified: 2026-11-28 14:00

Milestone M10. Agents such as Claude read lists, create lists, add items, and check items off, with the permissions of the person who connected them. Agents connect through OAuth, with the email sign-in as the login page. Markdown import creates a list from a Markdown checklist, as an agent tool and in the browser.

Rulings: D104 (milestone order). D111 and D112 are open in the Decision Queue; this design follows their recommendations until the owner answers.

## This folder

| Path | What it is |
|---|---|
| `README.md` | This record |
| `reviews/2026-11-28-code-review.md` | The agent review of this release's change, and what changed because of it |

## What the release changes

| Path | What it is |
|---|---|
| `go.mod`, `go.sum` | The official Go MCP SDK, `github.com/modelcontextprotocol/go-sdk` v1.8.0 |
| `internal/store/` | A ninth migration: OAuth clients, authorization codes, and grants |
| `internal/oauth/` | The authorization server: client registration, codes, tokens, and grants |
| `internal/agent/` | The MCP server and its tools |
| `internal/lists/` | `ParseMarkdown`, `Import`, `Create`, and `AddItems`; `NewID` moves here from `internal/web` |
| `internal/web/` | The OAuth routes, the consent and agents pages, the import route, `/mcp`, and the sign-in return to the consent page |
| `internal/auth/` | **Sign out everywhere** also disconnects agents |
| `cmd/lister/` | Wires the OAuth service into the server |
| `internal/web/templates/`, `static/` | The consent page, the agents page, and the import dialog on the index |
| `ARCHITECTURE.md`, `DESIGN.md`, `README.md` | How agents connect, the new pages, and how to connect Claude |

## Design

### The MCP server

- **Endpoint:** `https://li.uselister.com/mcp`, on the same service, using the SDK's Streamable HTTP handler in stateless mode with JSON responses. Stateless fits one machine with no server-to-client requests, and nothing about a session needs to be kept.
- **Built on the API's layer:** the tools call `lists.Service` with the token's person as the actor, the same calls and access checks the HTTP API makes. They don't call the HTTP API over the network, which would add a second sign-in path for no gain.
- **Bearer tokens only:** `/mcp` reads the `Authorization` header and never the session cookie, so a web page can't make a signed-in browser call it. The SDK's `RequireBearerToken` middleware checks the token and sends the `WWW-Authenticate` header that points clients to the metadata.
- **Limits:** tool calls that write count against the person's `MaxUserWrites`, the same bucket as the browser. A request body may be about 4 MB, so a list at its limits fits: 1,000 items of 1,000 characters, at up to 4 bytes each. A larger body gets 413. Every other route keeps 16 KB.

### Tools

Following D111's recommendation, the tools match the roadmap's four actions plus import. Nothing an agent can do deletes, edits, or shares, so a confused agent can't lose a person's data.

| Tool | Who can use it | What it does |
|---|---|---|
| `list_lists` | Anyone | The person's own lists and the lists shared with them: ID, title, owner for shared lists, and items left |
| `get_list` | Owner or shared person | One list's title and items, with each item's ID and check, as the person sees it. A hidden check stays hidden from their agent too |
| `create_list` | Anyone | A new list with an optional title and optional item texts. Returns its ID and link |
| `add_items` | Owner | Adds item texts to the end of a list |
| `set_checked` | Owner or shared person | Checks or unchecks one item |
| `import_markdown` | Anyone | Creates a list from a Markdown checklist. Returns its ID and link |

- `list_lists` and `get_list` carry the read-only hint. `set_checked` is idempotent.
- Errors come back as tool errors in plain words, such as "Only the list's owner can add items." A list the person can't see is "List not found," the same as the API's 404.
- Item texts follow the API's rules: up to 1,000 characters, no control characters. A list holds up to 1,000 items.

### Markdown import

- `lists.Import` parses the text and creates the list in one transaction, so a bad line creates nothing.
    - The first `# ` heading, before any item, is the title. Later headings are ignored.
    - `- [ ] text` is an unchecked item, and `- [x] text` or `- [X] text` a checked one. `*` and `+` work in place of `-`, and so do numbered items such as `1.`.
    - A plain bullet such as `- milk` is an unchecked item, so a pasted bullet list works too.
    - Leading spaces are ignored, so nested items come in flat, in order.
    - Other lines, such as paragraphs and blank lines, are skipped, and so are items with no text and rules such as `* * *`.
    - Text with no items is refused: "No checklist items found."
    - An item over 1,000 characters is refused with its line number, rather than cut short.
- It reads the export's format back exactly, so export then import gives the same list.
- Checked items are recorded as checked by the person importing.
- **In the browser:** the index gains a quiet **Import** button next to **New list**. It opens a dialog with a text box, "Paste a Markdown checklist," and **Import** and **Cancel**. **Import** posts to `POST /api/lists/import` with `{"markdown": "..."}` and opens the new list. An error shows in the dialog.

### OAuth

The MCP authorization spec (2025-11-25) has the MCP server act as an OAuth 2.1 resource server and name an authorization server. Lister is both, on one host. The SDK provides the resource-server side; the authorization server is new code in `internal/oauth`, using only the standard library.

- **Metadata:**
    - `GET /.well-known/oauth-protected-resource` and `/.well-known/oauth-protected-resource/mcp` (RFC 9728) name `https://li.uselister.com` as the authorization server and `lists` as the one scope.
    - `GET /.well-known/oauth-authorization-server` (RFC 8414) lists the endpoints, `code` as the only response type, `authorization_code` and `refresh_token` as the grant types, `S256` as the only PKCE method, and `none` as the only client authentication.
- **Client registration:** `POST /oauth/register`, dynamic client registration (RFC 7591), which Claude uses.
    - Public clients only: no client secrets. PKCE protects the code instead.
    - A redirect URI must be `https`, or `http` on `localhost` or `127.0.0.1` for desktop clients such as Claude Code. The host may hold only letters, digits, dots, and dashes, because the consent page puts it in its CSP header, which can't name an IPv6 address such as `[::1]`. No fragments. Up to 5 per client.
    - The client's name is kept to 100 printable characters and is shown on the consent page as the client's claim, never as fact.
    - Registration is limited per IP, 20 at once refilling over an hour, because Claude registers from servers many people share. Clients with no grant are deleted after a day.
    - Client ID metadata documents, the spec's newer option, need the server to fetch URLs that clients choose. That's left for later; Claude supports registration.
- **Authorization:** `GET /oauth/authorize`.
    - It checks the client, the exact redirect URI, `response_type=code`, an S256 `code_challenge`, and `resource`, which must be `https://li.uselister.com/mcp` when sent. A bad client or redirect URI shows an error page and never redirects. Other errors redirect back with `error`, as OAuth requires.
    - When the person isn't signed in, it sends them to the sign-in page and brings them back after. The return path rides in a short-lived cookie, and only a path starting `/oauth/authorize?` is accepted. Signing in with the code returns them to the consent page in the same browser. A link opened in another browser signs that browser in and goes to the index, as today.
    - The consent page says: "**<client name>** wants to use lister as you (<email>). It will be able to see your lists and lists shared with you, create lists, add items to your lists, and check items off. It will send you back to **<redirect host>**." Then **Allow** and **Cancel**.
    - **Allow** posts the form to `POST /oauth/authorize`, which checks the request again, creates a code, and redirects to the client. **Cancel** redirects with `error=access_denied`. The service's cross-origin protection refuses a post from another site, as it does for every form, and `frame-ancestors 'none'` keeps the page out of frames, so no separate consent token is needed.
    - The page's `form-action` CSP adds the redirect URI's origin, because browsers apply `form-action` to the redirect after a form post.
- **Codes:** 32 random bytes, stored hashed, used once, valid for 2 minutes, and bound to the client, redirect URI, PKCE challenge, and person. Any refused try uses the code up. A code used twice revokes the grant it made.
- **Redirect URIs:** matched exactly, except that an `http` loopback URI may come back on another port, because apps on the person's computer listen on whatever port is free (RFC 8252).
- **Tokens:** `POST /oauth/token`, form-encoded.
    - `authorization_code` checks the code, the client, the redirect URI, and the PKCE verifier. `refresh_token` checks the token and the client.
    - Access tokens last 1 hour. Refresh tokens last 30 days from their last use, and each use replaces the refresh token. Presenting a replaced refresh token more than 30 seconds after the rotation revokes the grant, because it means the token leaked. Within 30 seconds it's refused without revoking, for a client retrying a refresh whose response it lost.
    - Tokens are 32 random bytes, prefixed `lat_` and `lrt_` so a leaked one is easy to spot, and stored as SHA-256 hashes, like sessions.
    - Limited per IP, 60 at once refilling over a minute.
- **Grants:** one row per person and app, holding the current token hashes and when it was made and last used. Connecting the same app again replaces the row. Deleting the row disconnects the agent, and also stops the person's unused codes for that app, so a code issued a moment before can't become a new connection.
- **Clients:** a client that never got a grant is deleted after a day. One that did is kept after it's disconnected, so the app can connect again with the client ID it holds.
- **Cross-origin:** `/oauth/token`, `/oauth/register`, and `/mcp` take no cookies, so they're exempt from the service's cross-origin protection, which would refuse a browser-based MCP client. They don't send CORS headers, so a browser page can't read their responses; Claude calls them from its servers. The metadata endpoints allow any origin, as the spec expects.
- **Security events:** `oauth_registered`, `oauth_granted`, `oauth_denied`, `oauth_code_reused`, `oauth_refresh_reused`, and `oauth_revoked`, with addresses hashed as today.

### Connected agents

Following D112's recommendation:

- The index footer gains a quiet **Agents** link to `/agents`, which lists each connected agent by its name, with when it connected and was last used, and a **Disconnect** button. With none, it says "No agents are connected. To connect one, add `https://li.uselister.com/mcp` as a connector in Claude."
- **Sign out everywhere** also disconnects every agent and stops the person's unused codes, because it's the button for a lost device or a leaked sign-in.
- **Delete account** removes the person's grants with the account.

### Database

The ninth migration adds:

- `oauth_clients`: `id`, `name`, `redirect_uris` (JSON), `created_at`, `granted_at`.
- `oauth_codes`: `code_hash`, `client_id`, `user_id`, `redirect_uri`, `challenge`, `created_at`, `expires_at`, `used_at`, `grant_id`.
- `oauth_grants`: `id`, `client_id`, `user_id` (cascading on account delete), `access_hash`, `access_expires`, `refresh_hash`, `refresh_expires`, `old_refresh_hash`, `refreshed_at`, `created_at`, `last_used_at`.

## Human test

1. Sign in to lister in a browser. On the index, select **Import**, paste the text below, and select **Import**. A list named "Trip" opens with three items, and "Passport" is checked.

    ```markdown
    # Trip
    - [x] Passport
    - [ ] Charger
    - Snacks
    ```

2. Select **Export** on that list. The file reads back the same items, with "Snacks" as `- [ ] Snacks`.
3. In Claude on the web, go to **Customize** > **Connectors** (`https://claude.ai/customize/connectors`). Select **+ Add**, then **Add custom connector**.
    - Name it "Lister" and enter `https://li.uselister.com/mcp` exactly, with no trailing slash, because Claude requires the URL to match lister's metadata. Select **Continue**.
    - Claude should detect OAuth sign-in. Select **Continue**.
    - Under **Authentication**, choose **Sign in now**.
    - Under **OAuth client**, choose **Register automatically**. Lister supports registration but not yet **Use Claude's published identity**, the recommended default.
    - Select **Add**, then **Connect** if it shows. Lister's sign-in page opens: sign in with the code. The consent page names Claude and your address, and says it sends you back to `claude.ai`. Select **Allow**. Claude shows the connector as connected.
4. In a new chat, select **+** at the lower left, then **Connectors**, and turn on Lister. Ask Claude: "What lists do I have on lister?" It names your lists, including ones shared with you.
5. Ask Claude: "Make a lister list called Groceries with milk, eggs, and bread." Open lister: the list is there with three items.
6. Ask Claude: "Add coffee to my Groceries list, and check off eggs." Refresh the list: coffee is at the end, and eggs is checked.
7. As a shared person on a list someone else owns, ask Claude to add an item to it. Claude says only the owner can. Ask it to check an item off; the owner sees the check.
8. Ask Claude: "Make a list from this:" and paste the Markdown from step 1. A second "Trip" list appears.
9. Open the Claude phone app, start a chat, turn on Lister from **+** > **Connectors**, and ask about your lists. The connector belongs to your Claude account, so it works without adding it again.
10. In lister, open **Agents** from the index footer. Claude is listed. Select **Disconnect**. Ask Claude about your lists again: it asks you to connect again. Connect again from **Customize** > **Connectors**: the consent page opens, not an error.
11. Select **Sign out everywhere** in lister. Sign back in and open **Agents**: none are connected.
12. In a terminal, run `claude mcp add --transport http lister https://li.uselister.com/mcp`, then start Claude Code, run `/mcp`, select lister, and authenticate. The browser opens lister's consent page, naming Claude Code and sending you back to `localhost`. Select **Allow**, then ask Claude Code about your lists. Claude Code identifies itself with its own published identity, so if lister says it doesn't recognize the app, record that: Claude Code then needs the same support as the recommended option in step 3.
13. Optional, to learn whether lister needs that support soon: in Claude, remove the Lister connector and add it again as in step 3, but leave **OAuth client** at **Use Claude's published identity**. Record whether it connects.

Record each step's result under Results, and anything Claude did that read wrong.

## Results

### Human test, 2026-11-28

- **Run by:** the owner, on production.
- **Result:** all 13 steps passed, including Claude Code (step 12) and Claude's default **Use Claude's published identity** (step 13), which fell back to registration as Claude's docs describe. So D113's support for client ID metadata documents isn't needed yet.
- **Found:** asked to rename a list, Claude said it can't, and that the owner can rename it in lister. That's D111 working as intended: the tools don't edit or rename. It's the first sign the owner wants edits from an agent.
- **Changed:** nothing in v0.9.0. Renaming and editing from agents went to `BACKLOG.md`.

### Deploy, 2026-11-28

- **Run by:** Claude, with the owner's Fly account.
- **Result:** `fly deploy` built remotely and the machine passed its health check. `https://li.uselister.com/healthz` answers `ok`. Both OAuth metadata documents answer, and `/mcp` without a token answers 401 with a `WWW-Authenticate` header that points to the metadata.
- **Found:** one failed health check in the log at boot, before the service was listening; the next ones passed.
- **Changed:** nothing.

## Close-out

- [ ] Every file in this folder listed under "This folder", and the human test recorded under "Results"
- [ ] The version added to `CHANGELOG.md`
- [ ] The milestone's row and log entry added to `docs/history.md`
- [ ] The milestone removed from `ROADMAP.md`, so the next milestone is first in its list
- [ ] The release branch merged into the branch releases build on, with `git merge --ff-only`
- [ ] The release commit tagged, when the project tags releases: the commit that adds the version to `CHANGELOG.md`
- [ ] The release branch deleted with `git branch -d`, which refuses a branch that isn't merged
- [ ] The next release's branch created from the branch releases build on
- [ ] The branch releases build on pushed to the remote, with the close-out commit
