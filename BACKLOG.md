# Backlog

Everything not promised yet.

## Items

- **MCP server, first after v1:** an MCP server on the same service, so agents such as Claude can read lists, create lists, add items, and check items off, with the permissions of the person who connected them. Agents sign in through OAuth, with the email sign-in as the login page. This was milestone M5; it moved out of v1 so people use lister before agents do.
- **Tags:** tag a list, and view lists by tag. From the kickoff notes.
- **Shared users edit items:** let shared users add and edit items, for the shared grocery list. After v1, per D91. The owner asked for this again on 2026-11-27 as "collab mode": a per-list option that lets shared people edit.
- **Live updates:** show another person's changes instantly instead of on refresh.
- **WebMCP:** expose the browser app's actions to agents in the browser through WebMCP, once browsers support it without a flag.
- **Markdown import:** create a list from a Markdown checklist.
- **App store wrapper:** wrap the browser app for app stores, if browser installation proves too limited.
- **Offline use:** edit lists without a connection, and sync when it returns.
- **Check per-IP limits against real traffic:** phone carriers share one IP among many users. M6 allows 10 sign-in requests per IP refilling over 6 hours; watch for real people hitting it.
- **Site-wide brake on wrong codes:** an attacker with many IPs can spread code guesses across many addresses. Consider a global limit on failed codes, or longer codes per D95.
- **Expired code message:** when a code request has expired, show "That code expired" on the sign-in page instead of a blank form.
- **Home screen icon on iPhone:** add PNG icons and `apple-touch-icon`; iOS ignores the SVG manifest icon.
- **Insert and reorder items:** Enter on an item adds the next item below it, and drag to reorder. Sized on 2026-11-27 at about a day: the server and position numbers are small; touch dragging on phones needs a grip handle and pointer events, a move must sync like a text edit, and keyboard users need Alt+↑ and Alt+↓.
- **Empty untitled lists:** remove a list that ends up with no title and no items.
- **Move checked items to the end:** a list setting, chosen by the owner, that moves checked items into a "Checked" section below the others. Checked items stay in place by default.
- **Turn invites back on:** an address that stopped invites can't turn them on again.
- **International email addresses:** accept non-ASCII addresses safely, which sign-in and sharing reject.
- **Leave a shared list:** let a shared person remove a list from their index.
- **Copy list link:** a button that copies the list's URL to the clipboard, so the owner can send it to someone themselves, such as when no invite was sent.
- **Code lockout against a victim:** anyone can request sign-ins for an address and enter 10 wrong codes, pausing codes for that address for a day, and can keep it from getting sign-in emails. Links still work. From the M6 security review.
- **Per-user write limit:** a signed-in script can send writes in a loop, and every request needs the one database connection. From the M6 security review.
- **Redirect other hostnames:** the app also answers at `uselister.fly.dev`. Redirect any host other than `LISTER_BASE_URL`'s, except for the health check.
- **Sign out everywhere, and delete my account.** From the M6 security review.
- **Security event logging:** log rate-limit hits, code lockouts, and failed sign-ins, with the address hashed. Keep email addresses out of error logs, such as the share-removal path. From the M6 security review.
- **No directory listing under `/static/`.** From the M6 security review.
- **`Permissions-Policy` header.** From the M6 security review.
- **Christmas browser bar color:** in Christmas mode, set `theme-color` to match the page, so the phone browser bar isn't off-white or grey above the red valance.
- **Custom list address:** let the owner choose a readable slug for a list's URL instead of its ID. Access checks stay the same; old links must keep working.
- **Account colors:** let a user pick custom colors that apply to all their lists.
- **Archive lists:** hide a list from the index without deleting it, and delete from the index too. Deleting a list exists today, in its **Options** dialog.
- **Bulk actions on the index:** select several lists to archive, delete, or move at once.
- **Folders:** group lists into folders. Overlaps with tags; pick one before building.
- **Filter and sort the index:** by name, last change, or date created.
- **Show dates:** when a list was created and last changed. Both are already stored.
