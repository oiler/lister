# Code review of the M10 change

Created: 2026-11-28 12:30

An agent ran `/code-review high` on the uncommitted M10 change. Read-only. It ran `go vet` and `go test`, which passed. It found four important bugs and five smaller ones; all nine are fixed, each with a test that a mutation turns red.

## Findings and outcomes

| # | Finding | Outcome |
|---|---|---|
| 1 | Registration's cleanup deleted a client whose grant had been disconnected, so the app couldn't connect again with its client ID | Fixed: `oauth_clients.granted_at` marks a client that ever got a grant, and only clients without one are swept |
| 2 | Sign out everywhere and Disconnect left unused codes, so a code issued a moment before could become a new grant | Fixed: both delete the person's unused codes, for every app or for that app |
| 3 | A `[::1]` redirect URI couldn't finish, because CSP can't name an IPv6 address in `form-action` | Fixed: registration refuses IPv6 hosts |
| 4 | The 256 KB body limit was below a list at its limits, and an oversized body came back as 400, so the page said "Try again" | Fixed: about 4 MB, and an oversized body gets 413 with the page's "too long" message |
| 5 | A redirect URI's host could hold `,` or `;`, which would change the consent page's CSP header | Fixed: hosts may hold only letters, digits, dots, and dashes |
| 6 | A reused code returned "reused" even when revoking its grant failed | Fixed: the error is returned and logged instead |
| 7 | A client retrying a refresh after losing the response would have its connection revoked | Fixed: a replaced refresh token within 30 seconds of the rotation is refused without revoking |
| 8 | Connecting the same app again added a second grant, and the first one's refresh token kept working | Fixed: the new grant replaces the old one |
| 9 | `ParseMarkdown`'s comment overstated the round trip, and a rule such as `* * *` became an item | Fixed: rules are skipped, and the comment names the exceptions |
