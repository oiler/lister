# Backlog

Everything not promised yet.

## Items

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
- **Checked items stay in place:** a list setting, chosen by the owner, to keep checked items where they are instead of moving them to the "Checked" section. The owner prefers staying in place.
