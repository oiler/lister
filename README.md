# Lister

A lightweight app for making lists and sharing them by email. [PROJECT.md](PROJECT.md) explains why it exists.

## How to run it

Lister needs Go 1.27 or later.

```sh
LISTER_DEV=1 go run ./cmd/lister
```

Then open `http://localhost:8080`. Dev mode writes sign-in emails to the terminal instead of sending them. Without `LISTER_DEV=1`, the service refuses to start until a mail provider exists. `docs/versions/0.1.0/README.md` lists the other settings.
