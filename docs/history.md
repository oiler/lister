# History

Finished milestones, and a dated log of what happened along the way. `ROADMAP.md` holds the planned work. When a milestone finishes, add its row to "Finished milestones" and an entry to "Log."

## Finished milestones

| Milestone | Version | Done | Release folder |
|---|---|---|---|
| M1: Sign in | 0.1.0 | 2026-11-26 | `docs/versions/0.1.0/` |
| M2: Lists and items | 0.2.0 | 2026-11-26 | `docs/versions/0.2.0/` |
| M3: Sharing | 0.3.0 | 2026-11-26 | `docs/versions/0.3.0/` |
| M4: Owner options and export | 0.4.0 | 2026-11-26 | `docs/versions/0.4.0/` |
| M6: Deploy | 0.5.0 | 2026-11-27 | `docs/versions/0.5.0/` |
| M7: Christmas mode | 0.6.0 | 2026-11-27 | `docs/versions/0.6.0/` |
| M8: Hardening | 0.7.0 | 2026-11-27 | `docs/versions/0.7.0/` |
| M9: Everyday polish | 0.8.0 | 2026-11-27 | `docs/versions/0.8.0/` |
| M10: MCP server | 0.9.0 | 2026-11-28 | `docs/versions/0.9.0/` |
| M11: Collab mode | 0.10.0 | 2026-11-30 | `docs/versions/0.10.0/` |
| M12: Organizing lists | 0.11.0 | 2026-11-30 | `docs/versions/0.11.0/` |
| M13: Insert and reorder items | 0.12.0 | 2026-12-01 | `docs/versions/0.12.0/`, with the patch in `docs/versions/0.12.1/` |
| M14: Everyday polish II | 0.13.0 | 2026-12-01 | `docs/versions/0.13.0/` |
| M15: List styles | 0.14.0 | 2026-12-01 | `docs/versions/0.14.0/` |
| M16: Export all lists | 0.15.0 | 2026-12-01 | `docs/versions/0.15.0/` |
| M17: Header, footer, and controls | 0.16.0 | 2026-12-02 | `docs/versions/0.16.0/`, with the patches in `docs/versions/0.16.1/` and `docs/versions/0.16.2/` |

## Log

- 2026-11-26: Project created.
- 2026-11-26: Chose a web-first Go service with SQLite and a plain JavaScript browser app (D90, D94).
- 2026-11-26: M1 finished. An agent review led to a second round of sign-in hardening before release.
- 2026-11-26: Added `DESIGN.md` for the browser app.
- 2026-11-26: M2 finished. An agent review over five rounds fixed sync bugs before the commit. The owner chose to keep checked items in place by default. The Android keyboard check (human test step 10) is still open.
- 2026-11-26: M3 finished. Sharing sends invite emails, pending D96. Email addresses became ASCII-only.
- 2026-11-26: M4 finished. The owner ruled that shared people see each other's checks and that each item has one check state. D97 asks about the reverse takeover.
- 2026-11-26: The owner moved M5, the MCP server, from v1 to the backlog as the first thing after v1: people first, then agents.
- 2026-11-26: The owner accepted D96 (send invite emails) and D97 (the reverse takeover, as documented).
- 2026-11-27: The owner bought `uselister.com` (D99). The app runs at `li.uselister.com`, and the domain root is kept for a marketing site.
- 2026-11-27: Recorded D98 (Fly.io hosting) and D100 (Resend for email), which the owner answered on 2026-11-26.
- 2026-11-27: M6 finished. Lister runs at `https://li.uselister.com` on Fly.io in `iad`, with Resend email and Litestream backups to Tigris. A pre-deploy security review led to site-wide email caps, proxy-aware limits, and a per-user item cap. The owner accepted D101 (stay on Resend's free tier) and D102 (`iad`). The human test, including the v1 check, passed. Google Safe Browsing flagged the new domain; the owner requested a review.
- 2026-11-27: M7 finished. Christmas mode gives gift lists a department-store window look. The release also added an open-link button on items, and a note telling shared people the owner won't see which items they check, reversing v0.4.0's choice at the owner's request.
- 2026-11-27: Before the first push to the public GitHub repo, every commit's author and committer address was rewritten to the owner's GitHub noreply address, which changed every commit hash. Release records cite these old hashes:
    - `101ad03` is now `325cdbb`
    - `3d13c5f` is now `352bd9c`
    - `40dae7c` is now `c794fd2`
    - `759c39e` is now `e87072c`
    - `8c7d637` is now `fbc484f`
    - `c2b65e7` is now `b7fa97a`
- 2026-11-27: The owner set the order of the next milestones, M8 to M13 (D104), and chose tags over folders (D105).
- 2026-11-27: M8 finished. It closed the M6 security review's open items: a host redirect, no `/static/` listings, security event logging with keyed hashes, a per-user write limit, a site-wide wrong-code brake, known-device cookies against sign-in lockouts, sign out everywhere, and account deletion. An agent review found two important bugs, both fixed. The human test passed except step 6, the log check, which was skipped. The owner accepted D106 (known devices) and D107 (keyed hashes), which the release had built as recommended.
- 2026-11-27: M9 finished. Copy link, PNG home screen icons, leaving a shared list, turning invites off and on from the index, discarding empty lists, created and edited dates that ignore checks, and a Christmas browser bar. The owner moved Copy link and asked for the footer invite button during the human test, which passed.
- 2026-11-28: M10 finished. Claude connects to lister as an MCP server, with lister as its own OAuth server and the email sign-in as the login page. The owner limited agents to reading, creating, adding, and checking off (D111) and added an Agents page (D112). An agent review found nine issues, all fixed before the commit. Claude's connector dialog changed during the release; the human test passed with its new options, so client ID metadata documents stay in the backlog (D113).
- 2026-11-30: M11 finished. A per-list collab option lets shared people add, edit, and remove items (D115), and agents gained `edit_item` and `rename_list` (D116). Live updates moved to the backlog (D114), because lists already check every 3 seconds. An agent review found eight issues; seven were fixed before the commit.
- 2026-11-30: M12 finished. Tags, archive, and pin belong to each person (D117, D118, D120); deleting a shared list from the index leaves it (D119). The owner reframed archive as views, chose **Archive** as the word and **Active**, **Archived**, and **All** as the views, and asked for direct selection, which became a long press on phones and a round mark on desktop hover. One change was committed before its agent review; the review ran afterward and its seven findings were fixed.
- 2026-12-01: M13 finished. Enter adds or splits items, and items reorder by a grip or Alt+arrows; a move names the item it goes before, so devices moving at once don't collide. An agent review found nine issues, all fixed before the commit. After real use on a phone, the owner found swipes on the grip moved items, and v0.12.1 made touch drags wait for a 300 ms hold; its review found six issues, five fixed and one left to use. The owner passed both on a grocery trip. M13 was the last milestone planned under D104.
- 2026-12-01: M14 finished. Deleted items go to a 30-day trash with Undo, Delete checked items clears a list after a trip, sign-ins renew with use, and lists gain Copy as Markdown and a "Checked" heading. The owner accepted two departures from the roadmap, D140 and D141: an empty item is deleted for good with no Undo, and Trash sits below the list so collab people can reach it. An agent review found nine issues; seven were fixed and two kept as designed. The owner and a machine-led run in Chrome passed it on production.
- 2026-12-01: M15 finished. A list shows checkboxes, bullets, or numbers; other styles keep checks hidden, export as `- text` or `1. text`, and import picks the style from the Markdown. An agent review found nine issues, all fixed, including export escaping so a round trip keeps the style. The owner passed it on production and asked for dialogs to close on a click outside, which shipped in a second deploy after its own review.
- 2026-12-01: M16 finished. **Export all** downloads a zip with every list as Markdown, archived ones included, and optionally the lists shared with you, as you see them. An agent review found six minor issues; five were fixed, including Windows-reserved file names, and an empty zip for a user with no lists was kept. Claude Code's auto mode blocked Claude from deploying, so the owner ran `fly deploy`, then passed the human test on production.
- 2026-12-02: M17 finished. A front-end and design pass: the hand-drawn pen stroke, built first and passed in DevTools before anything depended on it; navy on paper with no dark mode; the `<li>` mark (D149), outlined from JetBrains Mono by `scripts/mark.py`; a header and footer; an Account page replacing Agents (D143); Options per role, with sharing options in Share and Archive and Tags for one list (D144 to D146). The release moved from its worktree to `master` before any code, at the owner's request. Each step had an agent review, and every important finding was fixed before its commit. The owner tested on production through three deploys and two rounds of feedback, then passed it. D151 (how far monospace goes) and D152 (the favicon crop) are open, and the build follows their recommendations.
- 2026-12-23: Brand follow-ups after v0.16.0, deployed to production and released as v0.16.1 (D205). The owner tried narrower marks on a phone and chose B, `li` large with the marigold brackets at the tile's edges, for the header, favicon, and app icons (D202, replacing D152). The written-out logo became `<lister>`, the whole name inside the tag (D203). The header became a navy band on every page, red on Christmas lists, and the logo replaced the back arrow as the way back to the index. The explorations are on the narrower marks page, https://claude.ai/artifact/3cprQZ87nimhwuFdibAZcc. Each change had an agent review before its commit.
- 2026-12-24: v0.16.2, a patch from the owner's use. On a Christmas list the header logo is red, with white letters and green brackets. The back arrow v0.16.1 removed returns, beside a list's title, while the logo stays a link back too. Each change had an agent review before its commit, and both were deployed the same day.
