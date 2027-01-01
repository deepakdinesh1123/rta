package repository

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/deepakdinesh1123/rta/backend/internal/config"
	"github.com/deepakdinesh1123/rta/backend/internal/db"
	_ "github.com/duckdb/duckdb-go/v2"
	"go.uber.org/zap"
)

// ducklakeRepository manages DuckLake Lakehouse storage, ingestion commits, and partition pruning.
type ducklakeRepository struct {
	db       *sql.DB
	mu       sync.Mutex
	s3Bucket string
	alias    string
	logger   *zap.Logger
}

var _ LakehouseRepository = (*ducklakeRepository)(nil)

// NewDuckLakeRepository initializes embedded DuckDB, loads extensions, configures S3, attaches DuckLake, and runs migrations.
func NewDuckLakeRepository(cfg *config.Config, logger *zap.Logger) (_ LakehouseRepository, err error) {
	sqlDB, err := sql.Open("duckdb", "")
	if err != nil {
		return nil, fmt.Errorf("failed to open embedded duckdb: %w", err)
	}
	defer func() {
		if err != nil {
			_ = sqlDB.Close()
		}
	}()

	// 1. Load pre-installed DuckDB extensions (fallback to INSTALL for unprovisioned host dev environments)
	driver := strings.ToLower(strings.TrimSpace(cfg.DB.Driver))
	isPostgres := strings.Contains(driver, "postgres")

	loadSQL := "LOAD httpfs; LOAD ducklake;"
	installSQL := "INSTALL httpfs; LOAD httpfs; INSTALL ducklake; LOAD ducklake;"
	if isPostgres {
		loadSQL += " LOAD postgres;"
		installSQL += " INSTALL postgres; LOAD postgres;"
	} else {
		loadSQL += " LOAD sqlite;"
		installSQL += " INSTALL sqlite; LOAD sqlite;"
	}
	if _, execErr := sqlDB.Exec(loadSQL); execErr != nil {
		if _, installErr := sqlDB.Exec(installSQL); installErr != nil {
			return nil, fmt.Errorf("failed to load duckdb extensions: %w", installErr)
		}
	}

	// 2. Configure S3 endpoint & credentials in DuckDB
	endpointHost := cfg.S3.EndpointHost()
	secretSQL := fmt.Sprintf(`
		CREATE SECRET IF NOT EXISTS rta_s3 (
			TYPE s3,
			KEY_ID '%s',
			SECRET '%s',
			REGION '%s',
			ENDPOINT '%s',
			USE_SSL %t,
			URL_STYLE '%s'
		);
	`, escapeSQLString(cfg.S3.AccessKeyID), escapeSQLString(cfg.S3.SecretAccessKey), escapeSQLString(cfg.S3.Region), escapeSQLString(endpointHost), cfg.S3.UseSSL(), cfg.S3.URLStyle())

	if _, err = sqlDB.Exec(secretSQL); err != nil {
		return nil, fmt.Errorf("failed to configure duckdb s3 secret: %w", err)
	}

	// 3. Resolve catalog connection string (SQLite WAL mode for local cross-instance visibility, or Postgres)
	catalogAttachStr, err := resolveDuckLakeCatalog(cfg, true)
	if err != nil {
		return nil, err
	}

	alias := "rta_lake"

	// 4. Attach DuckLake storage pointing to S3 (with automatic catalog schema migration)
	attachSQL := fmt.Sprintf("ATTACH '%s' AS %s (DATA_PATH 's3://%s/', AUTOMATIC_MIGRATION TRUE);", escapeSQLString(catalogAttachStr), alias, escapeSQLString(cfg.S3.Bucket))
	if _, err = sqlDB.Exec(attachSQL); err != nil {
		return nil, fmt.Errorf("failed to attach ducklake to s3: %w", err)
	}

	// 5. Run lakehouse schema migrations to ensure tables exist and are partitioned
	if err = db.RunDuckLakeMigrations(sqlDB); err != nil {
		return nil, fmt.Errorf("failed to run ducklake migrations: %w", err)
	}

	logger.Info("DuckLake lakehouse repository initialized and schema migrated successfully",
		zap.String("driver", driver),
		zap.String("bucket", cfg.S3.Bucket),
		zap.String("endpoint", endpointHost),
	)

	return &ducklakeRepository{
		db:       sqlDB,
		s3Bucket: cfg.S3.Bucket,
		alias:    alias,
		logger:   logger,
	}, nil
}

// Close closes the DuckDB connection.
func (c *ducklakeRepository) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.db != nil {
		return c.db.Close()
	}
	return nil
}

// withTx executes an operation within a transaction on the DuckLake database.
func (c *ducklakeRepository) withTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	return db.WithTx(ctx, c.db, fn)
}

// execTx executes a query inside an explicit transaction guard.
func (c *ducklakeRepository) execTx(ctx context.Context, query string, args ...any) error {
	return c.withTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, query, args...)
		return err
	})
}

// CommitParquet writes a staged local Parquet file into the DuckLake lakehouse table on S3 with explicit transaction protection.
func (c *ducklakeRepository) CommitParquet(ctx context.Context, signal, stagedParquetPath string) error {
	sig := strings.ToLower(strings.TrimSpace(signal))
	if sig != "traces" && sig != "metrics" && sig != "logs" {
		return fmt.Errorf("invalid telemetry signal %q", signal)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	tableName := fmt.Sprintf("%s.%s", c.alias, sig)
	insertSQL := fmt.Sprintf("INSERT INTO %s BY NAME SELECT * FROM read_parquet('%s');", tableName, escapeSQLString(stagedParquetPath))

	if err := c.execTx(ctx, insertSQL); err != nil {
		return fmt.Errorf("failed to commit %s into ducklake: %w", sig, err)
	}

	// Flush inlined data so physical Parquet files are immediately committed and cataloged
	flushSQL := fmt.Sprintf("SELECT * FROM ducklake_flush_inlined_data('%s');", c.alias)
	if _, err := c.db.ExecContext(ctx, flushSQL); err != nil {
		return fmt.Errorf("failed to flush ducklake inlined data for %s: %w", sig, err)
	}

	c.logger.Debug("Committed batch to DuckLake", zap.String("signal", sig), zap.String("stagedPath", stagedParquetPath))
	return nil
}

func signalTimestampColumn(signal string) string {
	switch strings.ToLower(strings.TrimSpace(signal)) {
	case "traces":
		return "start_time_unix_nano"
	case "metrics":
		return "time_unix_nano"
	case "logs":
		return "timestamp_unix_nano"
	default:
		return ""
	}
}

// EstimateScanBytes estimates total bytes to scan by querying DuckLake metadata,
// pruning by service partition values and per-file min/max timestamp column stats.
func (c *ducklakeRepository) EstimateScanBytes(ctx context.Context, signal string, services []string, startNano, endNano int64) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return estimateScanBytes(ctx, c.db, c.alias, signal, services, startNano, endNano)
}

func estimateScanBytes(ctx context.Context, sqlDB *sql.DB, alias, signal string, services []string, startNano, endNano int64) (int64, error) {
	metadataSchema := fmt.Sprintf("__ducklake_metadata_%s", alias)
	tsCol := signalTimestampColumn(signal)
	filterByTime := startNano > 0 && endNano > 0 && tsCol != ""

	var args []any
	var joins strings.Builder
	var where strings.Builder

	if filterByTime {
		fmt.Fprintf(&joins, `
			LEFT JOIN %s.ducklake_column col
			  ON col.table_id = t.table_id AND col.column_name = ? AND col.end_snapshot IS NULL
			LEFT JOIN %s.ducklake_file_column_stats cs
			  ON cs.data_file_id = f.data_file_id AND cs.column_id = col.column_id`,
			metadataSchema, metadataSchema)
		args = append(args, tsCol)
	}

	where.WriteString("WHERE t.table_name = ? AND f.end_snapshot IS NULL")
	args = append(args, signal)

	if len(services) > 0 {
		placeholders := make([]string, len(services))
		for i, s := range services {
			placeholders[i] = "?"
			args = append(args, s)
		}
		fmt.Fprintf(&where, `
			AND EXISTS (
				SELECT 1 FROM %s.ducklake_file_partition_value pv
				WHERE pv.data_file_id = f.data_file_id
				  AND pv.partition_value IN (%s)
			)`, metadataSchema, strings.Join(placeholders, ","))
	}

	if filterByTime {
		where.WriteString(`
			AND (
				cs.min_value IS NULL OR cs.max_value IS NULL
				OR (CAST(cs.max_value AS BIGINT) >= ? AND CAST(cs.min_value AS BIGINT) <= ?)
			)`)
		args = append(args, startNano, endNano)
	}

	query := fmt.Sprintf(`
		SELECT COALESCE(SUM(f.file_size_bytes), 0)
		FROM %s.ducklake_data_file f
		JOIN %s.ducklake_table t ON f.table_id = t.table_id
		%s
		%s;
	`, metadataSchema, metadataSchema, joins.String(), where.String())

	var totalBytes int64
	row := sqlDB.QueryRowContext(ctx, query, args...)
	if err := row.Scan(&totalBytes); err != nil {
		if strings.Contains(err.Error(), "does not exist") || strings.Contains(err.Error(), "not found") {
			return 0, nil
		}
		return 0, fmt.Errorf("failed to estimate scan bytes: %w", err)
	}

	return totalBytes, nil
}

func escapeSQLString(v string) string {
	return strings.ReplaceAll(v, "'", "''")
}

// resolveDuckLakeCatalog resolves the DuckLake catalog attachment string.
// In local SQLite mode, it uses a SQLite-backed DuckLake catalog with WAL mode enabled
// so separate writer (lakehouseRepository) and reader (queryExecutorRepository) DuckDB
// instances immediately share live commits without blocking each other.
func resolveDuckLakeCatalog(cfg *config.Config, initWAL bool) (string, error) {
	driver := strings.ToLower(strings.TrimSpace(cfg.DB.Driver))
	if strings.Contains(driver, "postgres") {
		return fmt.Sprintf("ducklake:postgres:%s", cfg.DB.DSN), nil
	}

	catalogFile := cfg.DB.DSN
	if !strings.HasSuffix(catalogFile, ".ducklake.sqlite") {
		catalogFile = catalogFile + ".ducklake.sqlite"
	}
	dir := filepath.Dir(catalogFile)
	if dir != "." && dir != "/" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", fmt.Errorf("failed to create ducklake catalog directory %s: %w", dir, err)
		}
	}

	if initWAL {
		sqliteDB, err := sql.Open("sqlite", catalogFile)
		if err != nil {
			return "", fmt.Errorf("failed to open sqlite ducklake catalog %s: %w", catalogFile, err)
		}
		_, walErr := sqliteDB.Exec("PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000;")
		_ = sqliteDB.Close()
		if walErr != nil {
			return "", fmt.Errorf("failed to configure WAL mode on sqlite ducklake catalog %s: %w", catalogFile, walErr)
		}
	}

	return fmt.Sprintf("ducklake:sqlite:%s", catalogFile), nil
}
