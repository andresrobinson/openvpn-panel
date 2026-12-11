package db

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

type Store struct {
	DB *sql.DB
}

var schema = `
CREATE TABLE IF NOT EXISTS admin_users (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	username TEXT UNIQUE NOT NULL,
	password_hash TEXT NOT NULL,
	totp_secret TEXT,
	role TEXT DEFAULT 'admin',
	created_at TEXT DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS vpn_users (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	common_name TEXT UNIQUE NOT NULL,
	username TEXT UNIQUE,
	password_hash TEXT,
	email TEXT,
	enabled INTEGER DEFAULT 1,
	created_at TEXT DEFAULT (datetime('now')),
	expires_at TEXT,
	notes TEXT
);

CREATE TABLE IF NOT EXISTS certificates (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id INTEGER REFERENCES vpn_users(id),
	serial_hex TEXT UNIQUE NOT NULL,
	type TEXT DEFAULT 'client',
	status TEXT DEFAULT 'valid',
	issued_at TEXT DEFAULT (datetime('now')),
	expires_at TEXT NOT NULL,
	fingerprint_sha256 TEXT
);

CREATE TABLE IF NOT EXISTS connections (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id INTEGER REFERENCES vpn_users(id),
	common_name TEXT NOT NULL,
	virtual_addr TEXT,
	real_addr TEXT,
	connected_at TEXT DEFAULT (datetime('now')),
	disconnected_at TEXT,
	bytes_in INTEGER DEFAULT 0,
	bytes_out INTEGER DEFAULT 0,
	duration_seconds INTEGER
);

CREATE TABLE IF NOT EXISTS traffic_samples (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	connection_id INTEGER REFERENCES connections(id),
	user_id INTEGER REFERENCES vpn_users(id),
	ts TEXT DEFAULT (datetime('now')),
	bytes_in INTEGER DEFAULT 0,
	bytes_out INTEGER DEFAULT 0
);

CREATE TABLE IF NOT EXISTS settings (
	key TEXT PRIMARY KEY,
	value TEXT
);

CREATE INDEX IF NOT EXISTS idx_certs_user ON certificates(user_id);
CREATE INDEX IF NOT EXISTS idx_conns_user ON connections(user_id);
CREATE INDEX IF NOT EXISTS idx_conns_common_name ON connections(common_name);
CREATE TABLE IF NOT EXISTS setup (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  mode TEXT DEFAULT '',
  finished INTEGER DEFAULT 0,
  data TEXT DEFAULT '{}',
  created_at TEXT DEFAULT (datetime('now')),
  updated_at TEXT DEFAULT (datetime('now'))
);

INSERT OR IGNORE INTO setup (id) VALUES (1);

CREATE TABLE IF NOT EXISTS audit_log (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ts TEXT DEFAULT (datetime('now')),
  actor TEXT,
  action TEXT NOT NULL,
  target TEXT,
  ip TEXT,
  result TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS revoked_tokens (
  jti TEXT PRIMARY KEY,
  expires_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_audit_ts ON audit_log(ts);
CREATE INDEX IF NOT EXISTS idx_traffic_ts ON traffic_samples(ts);
CREATE INDEX IF NOT EXISTS idx_traffic_user ON traffic_samples(user_id);
`

func Open(path string) (*Store, error) {
	d, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	d.SetMaxOpenConns(1)

	if _, err := d.Exec(`PRAGMA journal_mode=WAL`); err != nil {
		return nil, fmt.Errorf("set wal: %w", err)
	}
	if _, err := d.Exec(schema); err != nil {
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	s := &Store{DB: d}
	if err := s.ensureColumn("admin_users", "totp_pending", "TEXT"); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.DB.Close()
}