package integration_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/deepakdinesh1123/rta/backend/internal/config"
	"github.com/deepakdinesh1123/rta/backend/internal/repository"
	_ "github.com/duckdb/duckdb-go/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestDuckLakeRepository_CommitAndPrune(t *testing.T) {
	s3Server := startSeaweedFS(t)

	tempDir := t.TempDir()
	catalogPath := filepath.Join(tempDir, "test_catalog.ducklake")
	stagedPath := filepath.Join(tempDir, "staged.parquet")

	setupDB, err := sql.Open("duckdb", "")
	require.NoError(t, err)
	defer func() { _ = setupDB.Close() }()

	copySQL := "COPY (SELECT 'trace_001' AS trace_id, 'order-service' AS service_name, 1000000::BIGINT AS duration_nano) TO '" + stagedPath + "' (FORMAT PARQUET);"
	_, err = setupDB.Exec(copySQL)
	require.NoError(t, err)

	cfg := &config.Config{
		S3: config.S3Config{
			Endpoint:        s3Server.URL,
			Bucket:          defaultBucket,
			Region:          "us-east-1",
			ForcePathStyle:  true,
			AccessKeyID:     "any",
			SecretAccessKey: "any",
		},
		DB: config.DBConfig{
			Driver: "sqlite",
			DSN:    catalogPath,
		},
	}

	repo, err := repository.NewDuckLakeRepository(cfg, zap.NewNop())
	require.NoError(t, err)
	defer func() { _ = repo.Close() }()

	ctx := context.Background()
	require.NoError(t, repo.CommitParquet(ctx, "traces", stagedPath))

	allBytes, err := repo.EstimateScanBytes(ctx, "traces", nil, 0, 0)
	require.NoError(t, err)
	assert.Greater(t, allBytes, int64(0))

	matchedBytes, err := repo.EstimateScanBytes(ctx, "traces", []string{"order-service"}, 0, 0)
	require.NoError(t, err)
	assert.Equal(t, allBytes, matchedBytes)

	unmatchedBytes, err := repo.EstimateScanBytes(ctx, "traces", []string{"payment-service"}, 0, 0)
	require.NoError(t, err)
	assert.Equal(t, int64(0), unmatchedBytes, "non-matching service must be pruned")

	_ = os.Remove(stagedPath)
}

func TestDuckLakeRepository_EstimateScanBytesTimeWindow(t *testing.T) {
	s3Server := startSeaweedFS(t)

	tempDir := t.TempDir()
	catalogPath := filepath.Join(tempDir, "test_time_window.ducklake")
	oldPath := filepath.Join(tempDir, "old.parquet")
	newPath := filepath.Join(tempDir, "new.parquet")

	now := time.Now().UTC()
	oldTs := now.Add(-5 * 24 * time.Hour).UnixNano()
	newTs := now.UnixNano()

	setupDB, err := sql.Open("duckdb", "")
	require.NoError(t, err)
	defer func() { _ = setupDB.Close() }()

	_, err = setupDB.Exec(fmt.Sprintf(
		"COPY (SELECT 'trace_old' AS trace_id, 'order-service' AS service_name, %d::BIGINT AS start_time_unix_nano, 1000000::BIGINT AS duration_nano) TO '%s' (FORMAT PARQUET);",
		oldTs, oldPath,
	))
	require.NoError(t, err)

	_, err = setupDB.Exec(fmt.Sprintf(
		"COPY (SELECT 'trace_new' AS trace_id, 'order-service' AS service_name, %d::BIGINT AS start_time_unix_nano, 1000000::BIGINT AS duration_nano) TO '%s' (FORMAT PARQUET);",
		newTs, newPath,
	))
	require.NoError(t, err)

	cfg := &config.Config{
		S3: config.S3Config{
			Endpoint:        s3Server.URL,
			Bucket:          defaultBucket,
			Region:          "us-east-1",
			ForcePathStyle:  true,
			AccessKeyID:     "any",
			SecretAccessKey: "any",
		},
		DB: config.DBConfig{
			Driver: "sqlite",
			DSN:    catalogPath,
		},
	}

	repo, err := repository.NewDuckLakeRepository(cfg, zap.NewNop())
	require.NoError(t, err)
	defer func() { _ = repo.Close() }()

	ctx := context.Background()
	require.NoError(t, repo.CommitParquet(ctx, "traces", oldPath))
	require.NoError(t, repo.CommitParquet(ctx, "traces", newPath))

	bothBytes, err := repo.EstimateScanBytes(ctx, "traces", []string{"order-service"}, oldTs-int64(time.Minute), newTs+int64(time.Minute))
	require.NoError(t, err)
	assert.Greater(t, bothBytes, int64(0))

	recentBytes, err := repo.EstimateScanBytes(ctx, "traces", []string{"order-service"}, newTs-int64(time.Minute), newTs+int64(time.Minute))
	require.NoError(t, err)
	assert.Greater(t, recentBytes, int64(0))
	assert.Less(t, recentBytes, bothBytes, "narrow recent window must exclude older files from scan estimate")

	emptyBytes, err := repo.EstimateScanBytes(ctx, "traces", []string{"order-service"}, oldTs-int64(2*time.Hour), oldTs-int64(time.Hour))
	require.NoError(t, err)
	assert.Equal(t, int64(0), emptyBytes, "non-overlapping time window must estimate 0 bytes")
}

func TestQueryExecutorRepository_SandboxAndVisibility(t *testing.T) {
	s3Server := startSeaweedFS(t)

	tempDir := t.TempDir()
	catalogPath := filepath.Join(tempDir, "test_catalog.ducklake")
	stagedPath := filepath.Join(tempDir, "staged.parquet")

	setupDB, err := sql.Open("duckdb", "")
	require.NoError(t, err)
	defer func() { _ = setupDB.Close() }()

	_, err = setupDB.Exec("COPY (SELECT 'trace_001' AS trace_id, 'order-service' AS service_name, 1000000::BIGINT AS duration_nano) TO '" + stagedPath + "' (FORMAT PARQUET);")
	require.NoError(t, err)

	cfg := &config.Config{
		S3: config.S3Config{
			Endpoint:        s3Server.URL,
			Bucket:          defaultBucket,
			Region:          "us-east-1",
			ForcePathStyle:  true,
			AccessKeyID:     "any",
			SecretAccessKey: "any",
		},
		DB: config.DBConfig{
			Driver: "sqlite",
			DSN:    catalogPath,
		},
		Query: config.QueryConfig{
			Workers: 2,
		},
	}

	lakehouse, err := repository.NewDuckLakeRepository(cfg, zap.NewNop())
	require.NoError(t, err)
	defer func() { _ = lakehouse.Close() }()

	execRepo, err := repository.NewQueryExecutorRepository(cfg, zap.NewNop())
	require.NoError(t, err)
	defer func() { _ = execRepo.Close() }()

	ctx := context.Background()

	// Commit data AFTER query executor is initialized to verify live cross-instance visibility
	require.NoError(t, lakehouse.CommitParquet(ctx, "traces", stagedPath))

	rows, err := execRepo.Query(ctx, "SELECT count(*) FROM rta_lake.traces")
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	require.True(t, rows.Next())
	var cnt int64
	require.NoError(t, rows.Scan(&cnt))
	assert.Equal(t, int64(1), cnt, "sandboxed query executor must see live commits across instances")

	// Verify engine-level sandboxing blocks writes, config changes, and local file reads
	_, err = execRepo.Query(ctx, "DROP TABLE rta_lake.traces")
	assert.Error(t, err, "READ_ONLY attach must reject DROP TABLE")

	_, err = execRepo.Query(ctx, "SET disabled_filesystems = ''")
	assert.Error(t, err, "lock_configuration must reject SET")

	_, err = execRepo.Query(ctx, "SELECT * FROM read_parquet('"+stagedPath+"')")
	assert.Error(t, err, "LocalFileSystem disabled must reject read_parquet on local path")
}
