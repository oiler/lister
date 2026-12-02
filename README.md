# Lister

A lightweight app for making lists and sharing them by email. [PROJECT.md](PROJECT.md) explains why it exists.

## How to run it

Lister needs Go 1.27 or later.

```sh
LISTER_DEV=1 go run ./cmd/lister
```

Then open `http://localhost:8080`. Dev mode writes sign-in emails to the terminal instead of sending them.

## Connect Claude

Lister is an MCP server at `https://li.uselister.com/mcp`. In Claude, add it as a custom connector with that URL, then sign in to lister and allow Claude on the page that opens. In Claude Code, run `claude mcp add --transport http lister https://li.uselister.com/mcp`, then `/mcp` to sign in. The **Account** page, linked from the footer, disconnects it.

## How to deploy it

Lister runs on Fly.io at `https://li.uselister.com`, with Resend for email. `docs/versions/0.5.0/README.md` lists the production settings and the deploy steps. After the first deploy, `fly deploy` ships a new version.
