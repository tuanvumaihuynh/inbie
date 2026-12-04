package sqlite

import (
	"database/sql"
	"io"
	"testing"
)

func Writer(db *DB) *sql.DB {
	return db.writer
}

func Reader(db *DB) *sql.DB {
	return db.reader
}

func CloseAfter(err error, name string, c io.Closer) error {
	return closeAfter(err, name, c)
}

func SetSparseRoleSize(t testing.TB, size int) {
	old := sparseRoleSize
	sparseRoleSize = size
	t.Cleanup(func() { sparseRoleSize = old })
}
