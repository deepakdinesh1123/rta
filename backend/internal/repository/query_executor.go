package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/deepakdinesh1123/rta/backend/internal/config"
	_ "github.com/duckdb/duckdb-go/v2"
	"go.uber.org/zap"
)

// QueryExecutorRepository defines the contract for executing read-only analytical queries against DuckLake.
type QueryExecutorRepository interface {
	Close() error
	Query(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	SerializeSQL(ctx context.Context, query string) (string, error)
	EstimateScanBytes(ctx context.Context, signal string, services []string, startNano, endNano int64) (int64, error)
}

type queryExecutorRepository struct {
	db     *sql.DB
	alias  string
	logger *zap.Logger
}

var _ QueryExecutorRepository = (*queryExecutorRepository)(nil)

// NewQueryExecutorRepository creates a dedicated, bounded DuckDB query executor isolated from ingestion.
func NewQueryExecutorRepository(cfg *config.Config, logger *zap.Logger) (_ QueryExecutorRepository, err error) {
	sqlDB, err := sql.Open("duckdb", "")
	if err != nil {
		return nil, fmt.Errorf("failed to open query executor duckdb: %w", err)
	}
	defer func() {
		if err != nil {
			_ = sqlDB.Close()
		}
	}()

	// Bound connection pool to cfg.Query.Workers
	workers := cfg.Query.Workers
	if workers <= 0 {
		workers = 4
	}
	sqlDB.SetMaxOpenConns(workers)
	sqlDB.SetMaxIdleConns(workers)

	// 1. Load extensions (json is required for json_serialize_sql AST validation)
	driver := strings.ToLower(strings.TrimSpace(cfg.DB.Driver))
	isPostgres := strings.Contains(driver, "postgres")

	loadSQL := "LOAD httpfs; LOAD ducklake; LOAD json;"
	installSQL := "INSTALL httpfs; LOAD httpfs; INSTALL ducklake; LOAD ducklake; INSTALL json; LOAD json;"
	if isPostgres {
		loadSQL += " LOAD postgres;"
		installSQL += " INSTALL postgres; LOAD postgres;"
	} else {
		loadSQL += " LOAD sqlite;"
		installSQL += " INSTALL sqlite; LOAD sqlite;"
	}
	if _, execErr := sqlDB.Exec(loadSQL); execErr != nil {
		if _, installErr := sqlDB.Exec(installSQL); installErr != nil {
			return nil, fmt.Errorf("failed to load query duckdb extensions: %w", installErr)
		}
	}

	// 2. Configure S3 Secret
	secretSQL := fmt.Sprintf(`
		CREATE SECRET IF NOT EXISTS rta_query_s3 (
			TYPE s3,
			KEY_ID '%s',
			SECRET '%s',
			REGION '%s',
			ENDPOINT '%s',
			USE_SSL %t,
			URL_STYLE '%s'
		);
	`, escapeSQLString(cfg.S3.AccessKeyID), escapeSQLString(cfg.S3.SecretAccessKey), escapeSQLString(cfg.S3.Region), escapeSQLString(cfg.S3.EndpointHost()), cfg.S3.UseSSL(), cfg.S3.URLStyle())

	if _, err = sqlDB.Exec(secretSQL); err != nil {
		return nil, fmt.Errorf("failed to configure query duckdb s3 secret: %w", err)
	}

	// 3. Resolve catalog connection string and attach DuckLake in READ_ONLY mode
	catalogAttachStr, err := resolveDuckLakeCatalog(cfg, false)
	if err != nil {
		return nil, err
	}

	alias := "rta_lake"
	attachSQL := fmt.Sprintf("ATTACH '%s' AS %s (DATA_PATH 's3://%s/', READ_ONLY);", escapeSQLString(catalogAttachStr), alias, escapeSQLString(cfg.S3.Bucket))
	if _, err = sqlDB.Exec(attachSQL); err != nil {
		return nil, fmt.Errorf("failed to attach query ducklake to s3: %w", err)
	}

	// 4. Execution Sandboxing limits (applied after extensions/secrets/ATTACH, then locked)
	sandboxStmts := []string{
		"SET max_memory = '1GB'",
		"SET threads = 2",
		"SET allow_community_extensions = false",
		"SET allow_unsigned_extensions = false",
		"SET autoinstall_known_extensions = false",
		"SET autoload_known_extensions = false",
		"SET disabled_filesystems = 'LocalFileSystem'",
		"SET lock_configuration = true",
	}
	for _, stmt := range sandboxStmts {
		if _, err = sqlDB.Exec(stmt); err != nil {
			return nil, fmt.Errorf("failed to apply query sandbox setting %q: %w", stmt, err)
		}
	}

	logger.Info("Query executor repository initialized successfully",
		zap.Int("workers", workers),
		zap.String("bucket", cfg.S3.Bucket),
	)

	return &queryExecutorRepository{
		db:     sqlDB,
		alias:  alias,
		logger: logger,
	}, nil
}

// InstallDuckDBExtensions pre-installs all required DuckDB extensions into the
// current user's DuckDB extension directory (used during container image builds
// for air-gapped runtime startup).
func InstallDuckDBExtensions(ctx context.Context) error {
	sqlDB, err := sql.Open("duckdb", "")
	if err != nil {
		return fmt.Errorf("failed to open duckdb for extension install: %w", err)
	}
	defer func() { _ = sqlDB.Close() }()

	for _, ext := range []string{"httpfs", "ducklake", "json", "sqlite", "postgres"} {
		if _, err := sqlDB.ExecContext(ctx, fmt.Sprintf("INSTALL %s; LOAD %s;", ext, ext)); err != nil {
			return fmt.Errorf("failed to install duckdb extension %q: %w", ext, err)
		}
	}
	return nil
}

// Close closes the DuckDB query connection pool.
func (q *queryExecutorRepository) Close() error {
	if q.db != nil {
		return q.db.Close()
	}
	return nil
}

// Query executes an analytical query against DuckDB.
func (q *queryExecutorRepository) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return q.db.QueryContext(ctx, query, args...)
}

// SerializeSQL parses a SQL string into DuckDB's JSON AST without executing it.
func (q *queryExecutorRepository) SerializeSQL(ctx context.Context, query string) (string, error) {
	if strings.ContainsRune(query, '\x00') {
		return "", fmt.Errorf("SQL query contains invalid null byte")
	}
	escaped := strings.ReplaceAll(query, "'", "''")
	var astJSON string
	if err := q.db.QueryRowContext(ctx, fmt.Sprintf("SELECT CAST(json_serialize_sql('%s') AS VARCHAR)", escaped)).Scan(&astJSON); err != nil {
		return "", fmt.Errorf("failed to parse SQL: %w", err)
	}
	return astJSON, nil
}

// EstimateScanBytes queries DuckLake catalog metadata on the read-only query pool,
// keeping query admission completely isolated from ingestion writes.
func (q *queryExecutorRepository) EstimateScanBytes(ctx context.Context, signal string, services []string, startNano, endNano int64) (int64, error) {
	return estimateScanBytes(ctx, q.db, q.alias, signal, services, startNano, endNano)
}
