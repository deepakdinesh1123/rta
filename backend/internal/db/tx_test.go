package db

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

func TestWithTx_Commit(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	_, err = db.Exec("CREATE TABLE test (id INT, val TEXT);")
	require.NoError(t, err)

	ctx := context.Background()
	err = WithTx(ctx, db, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO test VALUES (1, 'hello');")
		return err
	})
	require.NoError(t, err)

	var val string
	err = db.QueryRow("SELECT val FROM test WHERE id = 1;").Scan(&val)
	require.NoError(t, err)
	assert.Equal(t, "hello", val)
}

func TestWithTx_RollbackOnError(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	_, err = db.Exec("CREATE TABLE test (id INT, val TEXT);")
	require.NoError(t, err)

	ctx := context.Background()
	err = WithTx(ctx, db, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO test VALUES (1, 'hello');")
		require.NoError(t, err)
		return errors.New("simulated error")
	})
	require.Error(t, err)

	var count int
	err = db.QueryRow("SELECT count(*) FROM test;").Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 0, count, "transaction must be rolled back on error")
}

func TestWithTx_RollbackOnPanic(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	_, err = db.Exec("CREATE TABLE test (id INT, val TEXT);")
	require.NoError(t, err)

	ctx := context.Background()
	assert.Panics(t, func() {
		_ = WithTx(ctx, db, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, "INSERT INTO test VALUES (1, 'hello');")
			require.NoError(t, err)
			panic("simulated panic")
		})
	})

	var count int
	err = db.QueryRow("SELECT count(*) FROM test;").Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 0, count, "transaction must be rolled back on panic")
}
