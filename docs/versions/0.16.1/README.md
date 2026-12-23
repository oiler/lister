# v0.16.1: a narrower mark and a navy header

Created: 2026-12-23 18:53

A patch to v0.16.0 (M17), released under D205. The brand follow-ups after v0.16.0 were built and deployed on 2026-12-23, then given this version. The four-character `<li>` tile read too wide as a small square, so the mark became B: `li` large with marigold brackets at the tile's edges (D202, replacing D152). The written-out logo became `<lister>` (D203). The header became a navy band on every page, with the logo as the way back to the lists page.

## What the release changes

| Path | What it is |
|---|---|
| `scripts/mark.py` | Draws the B mark, the `<lister>` wordmark, and the app icons |
| `internal/web/static/mark.svg`, `wordmark.svg`, `favicon.svg`, `icon.svg`, `icon-*.png`, `manifest.webmanifest` | The new mark, logo, and icons |
| `internal/web/templates/layout.html`, `home.html`, `account.html` | The navy header band, with the logo linking back to the lists page and no back arrow |
| `internal/web/static/app.css`, `internal/web/static/js/list.js` | The header band's styles, red on Christmas lists, and the small mark while searching |
| `internal/web/web_test.go`, `internal/web/api_test.go` | Tests updated for the new header |
| `DESIGN.md` | The B mark, the `<lister>` logo, and the header band |

## Design

The explorations and the options for D202 and D203 are on the narrower marks page, https://claude.ai/artifact/3cprQZ87nimhwuFdibAZcc. `DESIGN.md` records what was chosen.

## Results

### Human test, 2026-12-23

- **Run by:** the owner, in production.
- **Result:** passed. The owner tried B and D as the home screen icon on a phone before choosing B, and chose the logo and header from the live site.
- **Found:** nothing beyond the choices above.
- **Changed:** nothing after release.

Each change had an agent review before its commit. The project doesn't tag releases.
