// Package store is the runner's SQLite database, holding Trestle's own data and never a copy of
// anything a line's harness keeps (§3 and §6 of the plan). Imported sessions are the exception,
// since nothing else keeps them for Trestle (§14).
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"

	// The pure-Go driver keeps the Linux binary static, with no cgo.
	_ "modernc.org/sqlite"
)

// ErrNewerStore is returned for a database a newer runner has migrated past what this one knows,
// so an older runner never writes to a schema it doesn't understand.
var ErrNewerStore = errors.New("store: the database was written by a newer runner")

// migrations are applied in order, each once, and never edited after they ship: a change to the
// schema is a new migration at the end. The database's user_version counts those applied.
var migrations = []string{
	`CREATE TABLE projects (
		id INTEGER PRIMARY KEY,
		path TEXT NOT NULL UNIQUE
	);
	CREATE TABLE session_folders (
		id INTEGER PRIMARY KEY,
		name TEXT NOT NULL
	);
	CREATE TABLE sessions (
		session_id TEXT PRIMARY KEY,
		folder_id INTEGER REFERENCES session_folders (id) ON DELETE SET NULL,
		pinned INTEGER NOT NULL DEFAULT 0,
		title TEXT
	);
	CREATE TABLE settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	);
	CREATE TABLE prompt_keys (
		session_id TEXT NOT NULL,
		key TEXT NOT NULL,
		sent_at INTEGER NOT NULL,
		PRIMARY KEY (session_id, key)
	);`,
	// The search index keeps its messages in a table of their own, which the full-text table
	// indexes as external content, so a session's messages are replaced through an ordinary
	// index on session_id instead of a scan of the whole full-text table.
	`CREATE TABLE search_sessions (
		session_id TEXT PRIMARY KEY,
		updated_at TEXT NOT NULL,
		cursor TEXT NOT NULL
	);
	CREATE TABLE search_messages (
		id INTEGER PRIMARY KEY,
		session_id TEXT NOT NULL,
		message_id TEXT,
		role TEXT NOT NULL,
		text TEXT NOT NULL
	);
	CREATE INDEX search_messages_session ON search_messages (session_id);
	CREATE VIRTUAL TABLE search_text USING fts5 (
		text, content = 'search_messages', content_rowid = 'id', tokenize = 'unicode61 remove_diacritics 2'
	);
	CREATE TRIGGER search_message_added AFTER INSERT ON search_messages BEGIN
		INSERT INTO search_text (rowid, text) VALUES (new.id, new.text);
	END;
	CREATE TRIGGER search_message_removed AFTER DELETE ON search_messages BEGIN
		INSERT INTO search_text (search_text, rowid, text) VALUES ('delete', old.id, old.text);
	END;`,
	`CREATE TABLE attachments (
		attachment_id TEXT PRIMARY KEY,
		session_id TEXT NOT NULL,
		name TEXT NOT NULL,
		mime_type TEXT NOT NULL,
		size INTEGER NOT NULL,
		file TEXT NOT NULL,
		saved_at INTEGER NOT NULL
	);
	CREATE INDEX attachments_session ON attachments (session_id);
	CREATE INDEX attachments_saved ON attachments (saved_at);`,
	// Revoking a device deletes its row, so a revoked device is one the store doesn't have.
	`CREATE TABLE devices (
		device_id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		kind TEXT NOT NULL,
		platform TEXT NOT NULL,
		public_key BLOB NOT NULL,
		presence_key BLOB,
		paired_at INTEGER NOT NULL,
		last_seen_at INTEGER NOT NULL
	);`,
	// The runners this runner paired with as a device, so programs on its computer can drive them.
	// Their device keys are kept apart, in the Keychain or private files.
	`CREATE TABLE paired_runners (
		key_hash TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		addresses TEXT NOT NULL,
		device_id TEXT NOT NULL,
		paired_at INTEGER NOT NULL
	);`,
	// Favorites, read state, and archive. Times are Unix milliseconds. readSince is when the
	// runner started keeping read state, so a turn that ended before it doesn't count as unread.
	`ALTER TABLE projects ADD COLUMN favorite_order INTEGER;
	ALTER TABLE sessions ADD COLUMN read_at INTEGER;
	ALTER TABLE sessions ADD COLUMN marked_unread INTEGER NOT NULL DEFAULT 0;
	ALTER TABLE sessions ADD COLUMN archived_at INTEGER;
	INSERT INTO settings (key, value) VALUES ('readSince', CAST(strftime('%s', 'now') AS INTEGER) * 1000);`,
	// What each line last offered a session, as JSON, so a client can show a session's options
	// before one is open, even after a restart.
	`CREATE TABLE line_offers (
		line_id TEXT PRIMARY KEY,
		acp TEXT,
		acp_from_new INTEGER NOT NULL DEFAULT 0,
		commands TEXT
	);`,
	// Which notifications each device gets, and where Apple's push service reaches it. The apps on
	// the runner's own computer have the empty device ID, so this can't reference devices.
	`CREATE TABLE device_notifications (
		device_id TEXT PRIMARY KEY,
		needs_you INTEGER NOT NULL DEFAULT 1,
		finished INTEGER NOT NULL DEFAULT 1,
		push_token TEXT,
		push_environment TEXT,
		push_topic TEXT
	);`,
	// The build of the app each device last signed in with, and the expiry warnings sent for each
	// build, so a restart can't send one twice. app_expires_at is Unix seconds.
	`ALTER TABLE devices ADD COLUMN app_version TEXT;
	ALTER TABLE devices ADD COLUMN app_build TEXT;
	ALTER TABLE devices ADD COLUMN app_expires_at INTEGER;
	ALTER TABLE device_notifications ADD COLUMN build_expiry INTEGER NOT NULL DEFAULT 1;
	CREATE TABLE build_warnings (
		version TEXT NOT NULL,
		build TEXT NOT NULL,
		days INTEGER NOT NULL,
		PRIMARY KEY (version, build, days)
	);`,
	// A session's mode and options, such as its model and effort, as the runner last had them when
	// it closed the session, so opening it again shows them and loading it sets them back. Claude
	// Code keeps no effort with a session, so closing an idle one would otherwise lose it.
	// options is a JSON array of {"id", "value"}, in the order the line lists them. kept_at is
	// Unix milliseconds.
	`CREATE TABLE session_options (
		session_id TEXT PRIMARY KEY,
		mode_id TEXT,
		options TEXT NOT NULL,
		kept_at INTEGER NOT NULL
	);`,
	// The harness's version when each line's offer came from session/new, so a harness that
	// updated itself has its offer refreshed.
	`ALTER TABLE line_offers ADD COLUMN harness_version TEXT;`,
	// The pushes held back for sessions that finished, so a restart doesn't lose them. The title
	// is the harness's, and is read again when the push goes. finished_at is Unix milliseconds.
	`CREATE TABLE held_pushes (
		session_id TEXT PRIMARY KEY,
		what TEXT NOT NULL,
		finished_at INTEGER NOT NULL
	);`,
	// Sessions imported from harnesses Trestle has no line for, whose content no harness keeps for
	// it. An import is staged until it's whole, so one that's interrupted never shows. body is an
	// ACP update, compressed.
	`CREATE TABLE imported_sessions (
		session_id TEXT PRIMARY KEY,
		source TEXT NOT NULL,
		source_name TEXT NOT NULL,
		source_id TEXT NOT NULL,
		revision TEXT NOT NULL,
		title TEXT NOT NULL,
		cwd TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		deleted INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE imported_updates (
		id INTEGER PRIMARY KEY,
		session_id TEXT NOT NULL,
		body BLOB NOT NULL
	);
	CREATE INDEX imported_updates_session ON imported_updates (session_id);
	CREATE TABLE import_staging (
		id INTEGER PRIMARY KEY,
		import_id TEXT NOT NULL,
		body BLOB NOT NULL
	);
	CREATE INDEX import_staging_import ON import_staging (import_id);`,
}

// Store is the open database.
type Store struct {
	db *sql.DB
}

// Open opens the database at path, creating it readable only by its user, and applies the
// migrations it hasn't had yet.
func Open(ctx context.Context, path string) (*Store, error) {
	return open(ctx, path, migrations)
}

func open(ctx context.Context, path string, migrations []string) (*Store, error) {
	// Creating the file first sets its mode, since SQLite would create it with the umask's.
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600) //nolint:gosec // G304: the runner's own database, in its data directory.
	if err != nil {
		return nil, fmt.Errorf("store: creating the database: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("store: creating the database: %w", err)
	}

	dsn := "file:" + path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("store: opening the database: %w", err)
	}
	s := &Store{db: db}
	if err := s.migrate(ctx, migrations); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) migrate(ctx context.Context, migrations []string) error {
	var applied int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&applied); err != nil {
		return fmt.Errorf("store: reading the schema version: %w", err)
	}
	if applied > len(migrations) {
		return fmt.Errorf("%w: schema version %d, this runner knows %d", ErrNewerStore, applied, len(migrations))
	}
	for i := applied; i < len(migrations); i++ {
		if err := s.apply(ctx, i+1, migrations[i]); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) apply(ctx context.Context, version int, migration string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: starting migration %d: %w", version, err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, migration); err != nil {
		return fmt.Errorf("store: applying migration %d: %w", version, err)
	}
	// PRAGMA takes no parameters, and version is an int, so formatting it in is safe.
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
		return fmt.Errorf("store: recording migration %d: %w", version, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: committing migration %d: %w", version, err)
	}
	return nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}
