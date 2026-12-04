package sqlite

import (
	"database/sql"
	"io"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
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

func CountRoleMessages(t testing.TB, db *DB, role domain.MailboxRole) int {
	var size roleSize
	err := db.withReadTx(t.Context(), func(tx *sql.Tx) error {
		var err error
		size, err = getRoleSize(t.Context(), tx, role)

		return err
	})
	require.NoError(t, err)

	return size.count
}
