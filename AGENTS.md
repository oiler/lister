# AGENTS.md

## Files

- `README.md`: how to run the project, with a one-line description that links to `PROJECT.md`.
- `AGENTS.md`: a map of the project's files, one line for each file, and the project's own rules.
- `CLAUDE.md`: imports `AGENTS.md`.
- `ROADMAP.md`: planned work, in order. The controlling document.
- `BACKLOG.md`: everything not promised yet. Not promised.
- `CHANGELOG.md`: what shipped, for someone who uses it.
- `PROJECT.md`: why the product exists and what guides its tradeoffs. Evergreen.
- `ARCHITECTURE.md`: how lister is built, and why. Evergreen.
- `DESIGN.md`: the browser app's visual system: colors, type, components, and layout. Evergreen.
- `PATHWAYS.md`: files to add as the project grows.
- `.gitignore`: keeps local and secret files out of git.
- `Dockerfile`, `.dockerignore`: the production image.
- `fly.toml`: the Fly.io app. Secrets stay in Fly, never here.
- `deploy/`: the image's entrypoint and Litestream's backup config.
- `scripts/mark.py`: draws the `<li>` mark, wordmark, and app icons from JetBrains Mono ExtraBold. Run it with `uv run`; its docstring says how. After a run, copy `wordmark.svg`, `favicon.svg`, and `icon-180.png` into `site/public/`.
- `site/`: the marketing site at `uselister.com`. `site/public/` holds its pages, styles, `_headers`, and copies of the app's wordmark and icons; `site/wrangler.jsonc` configures Cloudflare. `README.md` says how to preview and deploy it.
- `docs/context/`: background, such as kickoff notes, research, and briefs. Artifacts.
- `docs/history.md`: finished milestones, and a dated log. Artifact.
- `docs/versions/`: one folder per release, with its record, specs, plans, and reviews. Its `README.md` explains the layout and the close-out. superpowers writes specs to `docs/versions/<version>/specs/` and plans to `docs/versions/<version>/plans/`, not to `docs/superpowers/`.

## Commands

- Run the service in dev mode: `LISTER_DEV=1 go run ./cmd/lister`
- Set up the JavaScript checks once: `npm install --ignore-scripts`
- Test: `go vet ./... && go test ./... && npm test && npm run check`

## Project rules

- In project documents, write items that carry details as list items with sublists. Use a table only when it fits better, such as rows that compare a few short attributes.
- Work on `master` in small commits. Use a short-lived branch only when a change spans more than a session.
- An agent reviews every code change before it's committed, for example with `/code-review`. Fix what the review confirms, or record why not in the commit message. The owner doesn't review code by hand unless they choose to.
