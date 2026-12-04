package sqlite

import "database/sql"

func Writer(db *DB) *sql.DB {
	return db.writer
}

func Reader(db *DB) *sql.DB {
	return db.reader
}
