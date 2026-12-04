package sqlite

import (
	"database/sql"
	"io"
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
