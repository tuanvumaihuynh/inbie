package sqlite

import (
	"context"
	"database/sql"
	"io"
	"io/fs"
	"testing"

	"github.com/pressly/goose/v3"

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

func MigrateTo(ctx context.Context, db *DB, version int64) error {
	migrations, err := fs.Sub(migrationFS, "migration")
	if err != nil {
		return err
	}

	provider, err := goose.NewProvider(goose.DialectSQLite3, db.writer, migrations)
	if err != nil {
		return err
	}

	_, err = provider.UpTo(ctx, version)

	return err
}

func SetSparseRoleSize(t testing.TB, size int) {
	old := sparseRoleSize
	sparseRoleSize = size
	t.Cleanup(func() { sparseRoleSize = old })
}

func CountRoleMessages(t testing.TB, db *DB, role domain.MailboxRole) int {
	var size sparseSize
	err := db.withReadTx(t.Context(), func(tx *sql.Tx) error {
		var err error
		size, err = getSetSize(t.Context(), tx, roleIDs, roleArgs(role))

		return err
	})
	require.NoError(t, err)

	return size.count
}
