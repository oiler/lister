# v0.16.2: a Christmas logo and the back arrow

Created: 2026-12-24 12:27

A patch to v0.16.0 (M17), after v0.16.1. Both changes came from the owner using lister on 2026-12-24, and both were built, reviewed, and deployed that day, then given this version.

- **The Christmas logo:** on a Christmas list, the header logo's tile turns red to blend into the red band. Its letters stay white, and its brackets turn green (`#6fbf85`), the garland's green lightened to 3.3:1 on the red.
- **The back arrow:** v0.16.1 removed the back arrow and made the logo the only way back. The owner missed it, so a list page has a `←` left of its title again. It goes back to the index with the same filters, like the logo, which stays a link too.

## What the release changes

| Path | What it is |
|---|---|
| `internal/web/static/app.css` | The Christmas logo's colors, and the back arrow's styles |
| `internal/web/templates/list.html` | The back arrow beside the title |
| `internal/web/static/js/back-link.js`, `list.js` | The arrow points at the index as the person left it, and saves before leaving, like the logo |
| `internal/web/web_test.go` | The list page has the back arrow |
| `DESIGN.md` | The Christmas logo and the back arrow |

## Results

### Machine-led tests, 2026-12-24

- **Run by:** Claude.
- **Result:** passed. `go vet`, `go test`, `npm test`, and `npm run check` pass. Headless Chrome screenshots of the header logo and the list heading, in normal and Christmas mode, show the intended colors and alignment.
- **Found:** an agent review of each change (`/code-review low`) found nothing.
- **Changed:** nothing after release.

The owner checks both in production. The project doesn't tag releases.
