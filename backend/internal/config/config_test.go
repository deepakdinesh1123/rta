package config

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad_Defaults(t *testing.T) {
	// Ensure clean environment for test
	_ = os.Unsetenv("ENV")
	_ = os.Unsetenv("HOST")
	_ = os.Unsetenv("PORT")
	_ = os.Unsetenv("DB_DRIVER")
	_ = os.Unsetenv("QUERY_WORKERS")
	_ = os.Unsetenv("QUERY_TIMEOUT_SECONDS")
	_ = os.Unsetenv("QUERY_TIMEOUT")

	cfg, err := Load()
	require.NoError(t, err)
	require.NotNil(t, cfg)

	assert.Equal(t, "production", cfg.Env)
	assert.Equal(t, "0.0.0.0", cfg.Host)
	assert.Equal(t, 8080, cfg.Port)
	assert.Equal(t, "/tmp/rta/spool", cfg.SpoolDir)
	assert.Equal(t, "/tmp/rta/output", cfg.OutputDir)
	assert.Equal(t, "snappy", cfg.Compression)
	assert.Equal(t, 15*time.Second, cfg.ReadTimeout)
	assert.Equal(t, 45*time.Second, cfg.WriteTimeout)
	assert.Equal(t, []string{"http://localhost:3000", "http://127.0.0.1:3000"}, cfg.CORSAllowedOrigins)

	// S3 defaults
	assert.Equal(t, "http://127.0.0.1:8333", cfg.S3.Endpoint)
	assert.Equal(t, "127.0.0.1:8333", cfg.S3.EndpointHost())
	assert.False(t, cfg.S3.UseSSL())
	assert.Equal(t, "path", cfg.S3.URLStyle())
	assert.Equal(t, "rta-telemetry", cfg.S3.Bucket)
	assert.Equal(t, "us-east-1", cfg.S3.Region)
	assert.True(t, cfg.S3.ForcePathStyle)
	assert.Equal(t, "any", cfg.S3.AccessKeyID)
	assert.Equal(t, "any", cfg.S3.SecretAccessKey)

	// DB defaults
	assert.Equal(t, "sqlite", cfg.DB.Driver)
	assert.Equal(t, "data/rta.db", cfg.DB.DSN)

	// Query defaults
	assert.Equal(t, 4, cfg.Query.Workers)
	assert.Equal(t, 32, cfg.Query.QueueCapacity)
	assert.Equal(t, 30*time.Second, cfg.Query.Timeout)
	assert.Equal(t, int64(2*1024*1024*1024), cfg.Query.MaxScanBytes)
	assert.Equal(t, int64(50*1024*1024), cfg.Query.MaxResultBytes)
	assert.Equal(t, int64(64*1024*1024), cfg.Query.CacheBytes)
	assert.Equal(t, 15*time.Second, cfg.Query.CacheTTL)
	assert.Equal(t, 14, cfg.Query.MaxQueryWindowDays)
}

func TestLoad_CustomEnvironment(t *testing.T) {
	t.Setenv("HOST", "127.0.0.1")
	t.Setenv("PORT", "9090")
	t.Setenv("DB_DRIVER", "postgres")
	t.Setenv("DB_DSN", "postgres://user:pass@localhost:5432/rta?sslmode=disable")
	t.Setenv("S3_BUCKET", "custom-bucket")
	t.Setenv("QUERY_WORKERS", "8")
	t.Setenv("QUERY_TIMEOUT_SECONDS", "45")
	t.Setenv("QUERY_MAX_SCAN_BYTES", "5368709120") // 5GB

	cfg, err := Load()
	require.NoError(t, err)

	assert.Equal(t, "127.0.0.1", cfg.Host)
	assert.Equal(t, 9090, cfg.Port)
	assert.Equal(t, "postgres", cfg.DB.Driver)
	assert.Equal(t, "postgres://user:pass@localhost:5432/rta?sslmode=disable", cfg.DB.DSN)
	assert.Equal(t, "postgres://user:xxxxx@localhost:5432/rta?sslmode=disable", cfg.DB.RedactedDSN())
	assert.Equal(t, "custom-bucket", cfg.S3.Bucket)
	assert.Equal(t, 8, cfg.Query.Workers)
	assert.Equal(t, 45*time.Second, cfg.Query.Timeout)
	assert.Equal(t, 50*time.Second, cfg.WriteTimeout)
	assert.Equal(t, int64(5368709120), cfg.Query.MaxScanBytes)

	// Verify key-value PostgreSQL DSN password redaction
	kvDB := DBConfig{Driver: "postgres", DSN: "host=localhost port=5432 user=rta password=supersecret dbname=rta sslmode=disable"}
	assert.Equal(t, "host=localhost port=5432 user=rta password=xxxxx dbname=rta sslmode=disable", kvDB.RedactedDSN())
}
