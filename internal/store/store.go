// Package store opens the SQLite database and applies the schema.
package store

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

// Each entry moves the schema up one version. Never edit an entry once it
// has shipped; append a new one.
var migrations = []string{
	`CREATE TABLE users (
		id         INTEGER PRIMARY KEY,
		email      TEXT    NOT NULL UNIQUE,
		created_at INTEGER NOT NULL
	);
	CREATE TABLE login_requests (
		id         TEXT    PRIMARY KEY,
		email      TEXT    NOT NULL,
		link_hash  BLOB    NOT NULL UNIQUE,
		code_hash  BLOB    NOT NULL,
		attempts   INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL,
		expires_at INTEGER NOT NULL,
		used_at    INTEGER
	);
	CREATE INDEX login_requests_email ON login_requests (email, created_at);
	CREATE TABLE sessions (
		token_hash BLOB    PRIMARY KEY,
		user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		created_at INTEGER NOT NULL,
		expires_at INTEGER NOT NULL
	);`,
	`CREATE TABLE lists (
		id         TEXT    PRIMARY KEY,
		owner_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		name       TEXT    NOT NULL DEFAULT '',
		version    INTEGER NOT NULL DEFAULT 1,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);
	CREATE INDEX lists_owner ON lists (owner_id, updated_at);
	CREATE TABLE items (
		id         TEXT    PRIMARY KEY,
		list_id    TEXT    NOT NULL REFERENCES lists (id) ON DELETE CASCADE,
		text       TEXT    NOT NULL DEFAULT '',
		checked    INTEGER NOT NULL DEFAULT 0,
		position   REAL    NOT NULL,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);
	CREATE INDEX items_list ON items (list_id, position);`,
	`CREATE TABLE shares (
		list_id    TEXT    NOT NULL REFERENCES lists (id) ON DELETE CASCADE,
		email      TEXT    NOT NULL,
		created_at INTEGER NOT NULL,
		PRIMARY KEY (list_id, email)
	);
	CREATE INDEX shares_email ON shares (email);
	CREATE TABLE invites (
		owner_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		list_id    TEXT    NOT NULL,
		email      TEXT    NOT NULL,
		created_at INTEGER NOT NULL
	);
	CREATE INDEX invites_owner ON invites (owner_id, created_at);
	CREATE INDEX invites_email ON invites (email, created_at);`,
	`ALTER TABLE lists ADD COLUMN hide_shared_checks INTEGER NOT NULL DEFAULT 0;
	ALTER TABLE lists ADD COLUMN hide_owner_checks INTEGER NOT NULL DEFAULT 0;
	ALTER TABLE lists ADD COLUMN checked_last INTEGER NOT NULL DEFAULT 0;
	ALTER TABLE items ADD COLUMN checked_by INTEGER REFERENCES users (id) ON DELETE SET NULL;`,
	`CREATE TABLE invite_blocks (
		email      TEXT    PRIMARY KEY,
		created_at INTEGER NOT NULL
	);
	CREATE TABLE optout_tokens (
		token_hash BLOB    PRIMARY KEY,
		email      TEXT    NOT NULL,
		created_at INTEGER NOT NULL
	);
	CREATE INDEX optout_tokens_created ON optout_tokens (created_at);`,
	`ALTER TABLE lists ADD COLUMN christmas INTEGER NOT NULL DEFAULT 0;`,
	`CREATE TABLE devices (
		token_hash BLOB    PRIMARY KEY,
		email      TEXT    NOT NULL,
		created_at INTEGER NOT NULL,
		expires_at INTEGER NOT NULL
	);
	CREATE INDEX devices_email ON devices (email, created_at);
	ALTER TABLE login_requests ADD COLUMN known INTEGER NOT NULL DEFAULT 0;
	-- Invites outlive a deleted account, so deleting and signing up again
	-- doesn't reset the site-wide and per-recipient invite caps.
	CREATE TABLE invites_new (
		owner_id   INTEGER REFERENCES users (id) ON DELETE SET NULL,
		list_id    TEXT    NOT NULL,
		email      TEXT    NOT NULL,
		created_at INTEGER NOT NULL
	);
	INSERT INTO invites_new SELECT owner_id, list_id, email, created_at FROM invites;
	DROP TABLE invites;
	ALTER TABLE invites_new RENAME TO invites;
	CREATE INDEX invites_owner ON invites (owner_id, created_at);
	CREATE INDEX invites_email ON invites (email, created_at);`,
	// edited_at changes with the title and items, not with checks, so it
	// doesn't tell a gift list's owner when someone picked something. It
	// starts at created_at, because updated_at also moved with checks.
	`ALTER TABLE lists ADD COLUMN edited_at INTEGER NOT NULL DEFAULT 0;
	UPDATE lists SET edited_at = created_at;`,
	// OAuth for agents (v0.9.0). Clients register themselves; a grant is one
	// person's connection of one client, holding its current tokens.
	`CREATE TABLE oauth_clients (
		id            TEXT    PRIMARY KEY,
		name          TEXT    NOT NULL,
		redirect_uris TEXT    NOT NULL,
		created_at    INTEGER NOT NULL,
		-- Set at the first grant. A client that never got one is swept after
		-- a day; one that did is kept, so its app can connect again.
		granted_at    INTEGER
	);
	CREATE TABLE oauth_grants (
		id               TEXT    PRIMARY KEY,
		client_id        TEXT    NOT NULL REFERENCES oauth_clients (id) ON DELETE CASCADE,
		user_id          INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		access_hash      BLOB    NOT NULL UNIQUE,
		access_expires   INTEGER NOT NULL,
		refresh_hash     BLOB    NOT NULL UNIQUE,
		refresh_expires  INTEGER NOT NULL,
		old_refresh_hash BLOB    UNIQUE,
		refreshed_at     INTEGER,
		created_at       INTEGER NOT NULL,
		last_used_at     INTEGER NOT NULL
	);
	CREATE INDEX oauth_grants_user ON oauth_grants (user_id);
	CREATE INDEX oauth_grants_client ON oauth_grants (client_id);
	CREATE TABLE oauth_codes (
		code_hash    BLOB    PRIMARY KEY,
		client_id    TEXT    NOT NULL REFERENCES oauth_clients (id) ON DELETE CASCADE,
		user_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		redirect_uri TEXT    NOT NULL,
		challenge    TEXT    NOT NULL,
		created_at   INTEGER NOT NULL,
		expires_at   INTEGER NOT NULL,
		used_at      INTEGER,
		grant_id     TEXT
	);
	CREATE INDEX oauth_codes_created ON oauth_codes (created_at);`,
	// Collab mode (v0.10.0): shared people add, edit, and remove items.
	`ALTER TABLE lists ADD COLUMN collab INTEGER NOT NULL DEFAULT 0;`,
	// Each person's own organization of lists (v0.11.0): archive, pin, and
	// tags. tag_key is the tag in lowercase, in every script, for matching;
	// tag keeps the person's spelling.
	`CREATE TABLE list_marks (
		user_id     INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		list_id     TEXT    NOT NULL REFERENCES lists (id) ON DELETE CASCADE,
		archived_at INTEGER,
		pinned      INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (user_id, list_id)
	);
	CREATE INDEX list_marks_list ON list_marks (list_id);
	CREATE UNIQUE INDEX list_marks_one_pin ON list_marks (user_id) WHERE pinned = 1;
	CREATE TABLE list_tags (
		user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
		list_id TEXT    NOT NULL REFERENCES lists (id) ON DELETE CASCADE,
		tag     TEXT    NOT NULL,
		tag_key TEXT    NOT NULL,
		PRIMARY KEY (user_id, list_id, tag_key)
	);
	CREATE INDEX list_tags_list ON list_tags (list_id);`,
	// The trash (v0.13.0): a deleted item keeps its row, with deleted_at set,
	// for 30 days.
	`ALTER TABLE items ADD COLUMN deleted_at INTEGER;
	CREATE INDEX items_trash ON items (deleted_at) WHERE deleted_at IS NOT NULL;`,
	// List styles (v0.14.0): checkbox, bullet, or number.
	`ALTER TABLE lists ADD COLUMN style TEXT NOT NULL DEFAULT 'checkbox';`,
}

// Open opens the database at path and brings its schema up to date.
func Open(path string) (*sql.DB, error) {
	dsn := "file:" + path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// SQLite allows one writer; a single connection avoids "database is locked"
	// errors between our own goroutines.
	db.SetMaxOpenConns(1)
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func migrate(db *sql.DB) error {
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	for i := version; i < len(migrations); i++ {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", i+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
