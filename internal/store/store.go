// Package store owns SQLite initialization, migrations and data-directory lifetime.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/gofrs/flock"
	_ "modernc.org/sqlite"
)

var ErrLocked = errors.New("gateway data directory is already in use")
var ErrNotFound = errors.New("not found")

type Store struct {
	// DB is the single-connection writer, including reads within write transactions.
	*sql.DB
	reader   *sql.DB
	dir      string
	lock     *flock.Flock
	once     sync.Once
	closeErr error

	approvalMu       sync.Mutex
	approvalRevision uint64
	approvalSnapshot approvalSnapshot
}

// Open takes a nonblocking process lock before opening or migrating the DB.
// The lock file is retained: unlinking it would let a third process lock a
// different inode while another process still owns the original one.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil { //nolint:gosec // G703: path is the user's own local data/socket path from configuration, not remote input
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	absolute, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	absolute, err = filepath.Abs(absolute)
	if err != nil {
		return nil, err
	}
	lock := flock.New(filepath.Join(absolute, "gateway.lock"), flock.SetPermissions(0600))
	ok, err := lock.TryLock()
	if err != nil {
		return nil, fmt.Errorf("lock gateway data directory: %w", err)
	}
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrLocked, absolute)
	}
	path := filepath.Join(absolute, "gateway.db")
	db, err := openDatabase(path)
	if err != nil {
		_ = lock.Unlock()
		return nil, err
	}
	reader, err := openSQLite(path, true)
	if err != nil {
		_ = db.Close()
		_ = lock.Unlock()
		return nil, err
	}
	if err := reader.Ping(); err != nil {
		_ = reader.Close()
		_ = db.Close()
		_ = lock.Unlock()
		return nil, fmt.Errorf("connect read-only sqlite pool: %w", err)
	}
	return &Store{DB: db, reader: reader, dir: absolute, lock: lock}, nil
}

func (s *Store) Close() error {
	s.once.Do(func() { s.closeErr = errors.Join(s.reader.Close(), s.DB.Close(), s.lock.Unlock()) })
	return s.closeErr
}

// Tx runs fn inside a database transaction on s.
func (s *Store) Tx(fn func(DBTX) error) error {
	return RunTx(s.DB, fn)
}

// RunTx runs fn inside a database transaction, rolling back on error or panic.
func RunTx(db *sql.DB, fn func(DBTX) error) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	committed = true
	return nil
}

func wrapNotFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: %w", ErrNotFound, err)
	}
	return err
}
