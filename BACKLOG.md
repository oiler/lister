# Backlog

Everything not promised yet.

## Items

- **MCP server, first after v1:** an MCP server on the same service, so agents such as Claude can read lists, create lists, add items, and check items off, with the permissions of the person who connected them. Agents sign in through OAuth, with the email sign-in as the login page. This was milestone M5; it moved out of v1 so people use lister before agents do.
- **Tags:** tag a list, and view lists by tag. From the kickoff notes.
- **Shared users edit items:** let shared users add and edit items, for the shared grocery list. After v1, per D91.
- **Live updates:** show another person's changes instantly instead of on refresh.
- **WebMCP:** expose the browser app's actions to agents in the browser through WebMCP, once browsers support it without a flag.
- **Markdown import:** create a list from a Markdown checklist.
- **App store wrapper:** wrap the browser app for app stores, if browser installation proves too limited.
- **Offline use:** edit lists without a connection, and sync when it returns.
- **Per-IP limits for M6:** take the client IP from a trusted proxy header, and replace the fixed window with a sliding window or token bucket. Phone carriers share one IP among many users, so the per-IP limits need checking against real traffic.
- **Site-wide brake on wrong codes:** an attacker with many IPs can spread code guesses across many addresses. Consider a global limit on failed codes, or longer codes per D95.
- **Expired code message:** when a code request has expired, show "That code expired" on the sign-in page instead of a blank form.
- **Home screen icon on iPhone:** add PNG icons and `apple-touch-icon`; iOS ignores the SVG manifest icon.
- **Insert and reorder items:** Enter on an item adds the next item below it, and drag to reorder.
- **Empty untitled lists:** remove a list that ends up with no title and no items.
- **Move checked items to the end:** a list setting, chosen by the owner, that moves checked items into a "Checked" section below the others. Checked items stay in place by default.
- **Invite opt-out:** an unsubscribe or "block invites" link in invite emails, before a real mail provider goes live in M6.
- **International email addresses:** accept non-ASCII addresses safely, which sign-in and sharing reject.
- **Leave a shared list:** let a shared person remove a list from their index.
