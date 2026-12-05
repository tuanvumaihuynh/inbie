package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"

	sqlitedriver "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// readerConns is how many connections read at once. SQLite in WAL mode lets them read
// while the writer writes.
const readerConns = 4

// DB is one SQLite file opened twice: one connection that writes, because SQLite takes
// one writer at a time, and a pool of connections that only read.
type DB struct {
	writer *sql.DB
	reader *sql.DB
}

// Open opens the database file at path, creating it when missing.
func Open(ctx context.Context, path string) (*DB, error) {
	writer, err := openPool(ctx, path, 1, url.Values{
		"_txlock": {"immediate"},
		"_pragma": {"recursive_triggers(1)"},
	})
	if err != nil {
		return nil, fmt.Errorf("open writer: %w", err)
	}

	reader, err := openPool(ctx, path, readerConns, url.Values{"_pragma": {"query_only(1)"}})
	if err != nil {
		return nil, closeAfter(fmt.Errorf("open readers: %w", err), "writer", writer)
	}

	return &DB{writer: writer, reader: reader}, nil
}

func openPool(ctx context.Context, path string, conns int, extra url.Values) (*sql.DB, error) {
	params := url.Values{"_pragma": {
		"busy_timeout(5000)",
		"journal_mode(WAL)",
		"synchronous(NORMAL)",
		"foreign_keys(1)",
		"journal_size_limit(33554432)",
		"temp_store(MEMORY)",
	}}
	for k, v := range extra {
		params[k] = append(params[k], v...)
	}

	pool, err := sql.Open("sqlite", "file:"+path+"?"+params.Encode())
	if err != nil {
		return nil, fmt.Errorf("open: %w", err)
	}

	pool.SetMaxOpenConns(conns)
	pool.SetMaxIdleConns(conns)
	pool.SetConnMaxIdleTime(0)
	pool.SetConnMaxLifetime(0)

	if err := pool.PingContext(ctx); err != nil {
		return nil, closeAfter(fmt.Errorf("ping: %w", err), "pool", pool)
	}

	return pool, nil
}

// closeAfter closes c, which err made useless, and adds a failure to close to err.
func closeAfter(err error, name string, c io.Closer) error {
	if closeErr := c.Close(); closeErr != nil {
		return errors.Join(err, fmt.Errorf("close %s: %w", name, closeErr))
	}

	return err
}

// Close updates the query planner's statistics where they are stale, then closes every
// connection.
func (db *DB) Close() error {
	var errs []error
	if _, err := db.writer.Exec(`PRAGMA optimize`); err != nil {
		errs = append(errs, fmt.Errorf("optimize: %w", err))
	}

	if err := db.reader.Close(); err != nil {
		errs = append(errs, fmt.Errorf("close readers: %w", err))
	}

	if err := db.writer.Close(); err != nil {
		errs = append(errs, fmt.Errorf("close writer: %w", err))
	}

	return errors.Join(errs...)
}

// WithTx runs txFunc in a write transaction. It commits when txFunc returns nil and
// rolls back otherwise. When txFunc panics, it rolls back and panics again.
func (db *DB) WithTx(ctx context.Context, txFunc func(*sql.Tx) error) (err error) {
	tx, err := db.writer.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}

		if err != nil {
			err = rollBack(tx, err)
		}
	}()

	if err = txFunc(tx); err != nil {
		return err
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}

// isNoRowsError reports whether err is database/sql's "no rows" error.
func isNoRowsError(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}

// isUniqueError reports whether err is a broken UNIQUE or PRIMARY KEY constraint on
// columns, as SQLite names them: "accounts.email" or "threads.account_id,
// threads.gmail_thread_id".
func isUniqueError(err error, columns string) bool {
	var sqliteErr *sqlitedriver.Error
	if !errors.As(err, &sqliteErr) {
		return false
	}

	code := sqliteErr.Code()
	if code != sqlite3.SQLITE_CONSTRAINT_UNIQUE && code != sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY {
		return false
	}

	return strings.Contains(sqliteErr.Error(), "constraint failed: "+columns+" (")
}

// isForeignKeyError reports whether err is a broken FOREIGN KEY constraint.
func isForeignKeyError(err error) bool {
	var sqliteErr *sqlitedriver.Error
	if !errors.As(err, &sqliteErr) {
		return false
	}

	return sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY
}

// withReadTx runs txFunc in a read transaction, so its queries see one snapshot.
func (db *DB) withReadTx(ctx context.Context, txFunc func(*sql.Tx) error) (err error) {
	tx, err := db.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return fmt.Errorf("begin read transaction: %w", err)
	}
	defer func() {
		err = rollBack(tx, err)
	}()

	return txFunc(tx)
}

// rollBack rolls tx back after err and adds a failure to roll back to err. A
// transaction that already ended needs no roll back.
func rollBack(tx *sql.Tx, err error) error {
	if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
		return errors.Join(err, fmt.Errorf("roll back transaction: %w", rbErr))
	}

	return err
}
