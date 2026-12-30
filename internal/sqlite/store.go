// Package sqlite keeps admissions in one SQLite file.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite" // The driver.

	"github.com/knoppiks/knockin/internal/admission"
)

// migrations update the schema. The version of a file is the number of the ones it has. Never
// change one that a release contains: add a new one.
var migrations = []string{
	`CREATE TABLE admissions (
		prefix  TEXT    NOT NULL,
		owner   TEXT    NOT NULL,
		name    TEXT    NOT NULL,
		created INTEGER NOT NULL,
		expires INTEGER NOT NULL,
		PRIMARY KEY (prefix, owner)
	) STRICT`,
}

// Store is an admission.Store in a SQLite file. Its times are Unix times in milliseconds.
type Store struct {
	db *sql.DB
}

// Open opens or creates the file at path and locks it until Close. If another process has the
// lock, Open waits for it, but not longer than lockTimeout.
func Open(ctx context.Context, path string, lockTimeout time.Duration) (*Store, error) {
	source, err := prepare(path, lockTimeout)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", source)
	if err != nil {
		return nil, err
	}
	// The connection holds the lock, so there must be only one.
	db.SetMaxOpenConns(1)
	if err := migrate(ctx, db); err != nil {
		return nil, errors.Join(fmt.Errorf("open %s: %w", path, err), db.Close())
	}
	return &Store{db: db}, nil
}

// prepare creates the file, because SQLite would let other users read it, and returns the
// data source name.
func prepare(path string, lockTimeout time.Duration) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	file, err := os.OpenFile(absolute, os.O_RDWR|os.O_CREATE, 0o600) // #nosec G304 -- the operator sets the path
	if err != nil {
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	query := url.Values{
		"_pragma": {
			fmt.Sprintf("busy_timeout(%d)", lockTimeout.Milliseconds()),
			"locking_mode(EXCLUSIVE)",
			"synchronous(FULL)",
			"temp_store(MEMORY)",
		},
		"_txlock": {"exclusive"},
	}
	return (&url.URL{Scheme: "file", Path: absolute, RawQuery: query.Encode()}).String(), nil
}

// migrate also takes the lock, even if the schema is up to date.
func migrate(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > len(migrations) {
		return fmt.Errorf("the file has schema version %d, but this version of knockin supports only %d", version, len(migrations))
	}
	for _, migration := range migrations[version:] {
		if _, err := tx.ExecContext(ctx, migration); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", len(migrations))); err != nil {
		return err
	}
	return tx.Commit()
}

// Close closes the file and releases the lock.
func (s *Store) Close() error {
	return s.db.Close()
}

// Load returns all admissions, including expired ones.
func (s *Store) Load(ctx context.Context) ([]admission.Admission, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT prefix, owner, name, created, expires FROM admissions")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var loaded []admission.Admission
	for rows.Next() {
		var a admission.Admission
		var prefix string
		var created, expires int64
		if err := rows.Scan(&prefix, &a.Owner, &a.Name, &created, &expires); err != nil {
			return nil, err
		}
		if a.Prefix, err = netip.ParsePrefix(prefix); err != nil {
			return nil, err
		}
		a.Created, a.Expires = time.UnixMilli(created), time.UnixMilli(expires)
		loaded = append(loaded, a)
	}
	return loaded, rows.Err()
}

// Save adds an admission or replaces the one with the same key.
func (s *Store) Save(ctx context.Context, a admission.Admission) error {
	_, err := s.db.ExecContext(ctx,
		"INSERT OR REPLACE INTO admissions (prefix, owner, name, created, expires) VALUES (?, ?, ?, ?, ?)",
		a.Prefix.String(), a.Owner, a.Name, a.Created.UnixMilli(), a.Expires.UnixMilli())
	return err
}

// Renew stores a new end, but only if key and creation time are still the same.
func (s *Store) Renew(ctx context.Context, a admission.Admission) error {
	_, err := s.db.ExecContext(ctx,
		"UPDATE admissions SET expires = ? WHERE prefix = ? AND owner = ? AND created = ?",
		a.Expires.UnixMilli(), a.Prefix.String(), a.Owner, a.Created.UnixMilli())
	return err
}

// Remove deletes an admission. It is not an error if there is none.
func (s *Store) Remove(ctx context.Context, key admission.Key) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM admissions WHERE prefix = ? AND owner = ?", key.Prefix.String(), key.Owner)
	return err
}
