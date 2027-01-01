package config

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
)

// S3Config holds S3 / SeaweedFS storage configuration.
type S3Config struct {
	Endpoint        string `env:"S3_ENDPOINT" envDefault:"http://127.0.0.1:8333"`
	Bucket          string `env:"S3_BUCKET" envDefault:"rta-telemetry"`
	Region          string `env:"S3_REGION" envDefault:"us-east-1"`
	ForcePathStyle  bool   `env:"S3_FORCE_PATH_STYLE" envDefault:"true"`
	AccessKeyID     string `env:"AWS_ACCESS_KEY_ID" envDefault:"any"`
	SecretAccessKey string `env:"AWS_SECRET_ACCESS_KEY" envDefault:"any"`
}

// EndpointHost returns the S3 endpoint host[:port] without URL scheme or trailing slash (as expected by DuckDB).
func (s S3Config) EndpointHost() string {
	ep := strings.TrimSpace(s.Endpoint)
	if u, err := url.Parse(ep); err == nil && u.Host != "" {
		return u.Host
	}
	ep = strings.TrimPrefix(ep, "http://")
	ep = strings.TrimPrefix(ep, "https://")
	return strings.TrimRight(ep, "/")
}

// UseSSL reports whether the configured S3 endpoint uses HTTPS.
func (s S3Config) UseSSL() bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(s.Endpoint)), "https://")
}

// URLStyle returns the DuckDB S3 URL style ("path" or "vhost") derived from ForcePathStyle.
func (s S3Config) URLStyle() string {
	if s.ForcePathStyle {
		return "path"
	}
	return "vhost"
}

// DBConfig holds relational catalog database configuration (SQLite or PostgreSQL).
type DBConfig struct {
	Driver string `env:"DB_DRIVER" envDefault:"sqlite"`
	DSN    string `env:"DB_DSN" envDefault:"data/rta.db"`
}

var kvPasswordRe = regexp.MustCompile(`(?i)(\bpassword\s*=\s*)('(?:\\'|[^'])*'|\S+)`)

// RedactedDSN returns the DSN with any embedded URL or key-value credentials masked for safe logging.
func (d DBConfig) RedactedDSN() string {
	if u, err := url.Parse(d.DSN); err == nil && u.Scheme != "" && u.User != nil {
		return u.Redacted()
	}
	return kvPasswordRe.ReplaceAllString(d.DSN, "${1}xxxxx")
}

// QueryConfig holds settings for native DuckDB query execution, limits, and result cache.
type QueryConfig struct {
	Workers            int           `env:"QUERY_WORKERS" envDefault:"4"`
	QueueCapacity      int           `env:"QUERY_QUEUE_CAPACITY" envDefault:"32"`
	Timeout            time.Duration `env:"QUERY_TIMEOUT" envDefault:"30s"`
	TimeoutSeconds     int           `env:"QUERY_TIMEOUT_SECONDS" envDefault:"0"`
	MaxScanBytes       int64         `env:"QUERY_MAX_SCAN_BYTES" envDefault:"2147483648"` // 2GB
	MaxResultBytes     int64         `env:"QUERY_MAX_RESULT_BYTES" envDefault:"52428800"`  // 50MB
	CacheBytes         int64         `env:"QUERY_CACHE_BYTES" envDefault:"67108864"`      // 64MB
	CacheTTL           time.Duration `env:"QUERY_CACHE_TTL" envDefault:"15s"`
	CacheTTLSeconds    int           `env:"QUERY_CACHE_TTL_SECONDS" envDefault:"0"`
	MaxQueryWindowDays int           `env:"MAX_QUERY_WINDOW_DAYS" envDefault:"14"`
}

// Config represents server configuration loaded from environment variables.
type Config struct {
	Env         string `env:"ENV" envDefault:"production"`
	Host        string `env:"HOST" envDefault:"0.0.0.0"`
	Port        int    `env:"PORT" envDefault:"8080"`
	SpoolDir    string `env:"SPOOL_DIRECTORY" envDefault:"/tmp/rta/spool"`
	OutputDir   string `env:"OUTPUT_DIRECTORY" envDefault:"/tmp/rta/output"`
	Compression string `env:"COMPRESSION" envDefault:"snappy"`

	S3    S3Config
	DB    DBConfig
	Query QueryConfig

	ReadTimeout  time.Duration `env:"READ_TIMEOUT" envDefault:"15s"`
	WriteTimeout time.Duration `env:"WRITE_TIMEOUT" envDefault:"45s"`

	OTLPMaxBodyBytes         int64    `env:"OTLP_MAX_BODY_BYTES" envDefault:"33554432"`         // 32 MiB
	OTLPMaxDecompressedBytes int64    `env:"OTLP_MAX_DECOMPRESSED_BYTES" envDefault:"67108864"` // 64 MiB
	IngestMaxConcurrent      int      `env:"INGEST_MAX_CONCURRENT" envDefault:"16"`
	CORSAllowedOrigins       []string `env:"CORS_ALLOWED_ORIGINS" envSeparator:"," envDefault:"http://localhost:3000,http://127.0.0.1:3000"`
}

// LoadConfig loads configuration from environment variables with sensible defaults.
func LoadConfig() *Config {
	cfg, err := Load()
	if err != nil {
		panic(fmt.Sprintf("failed to load configuration: %v", err))
	}
	return cfg
}

// Load parses environment variables into a new Config instance.
func Load() (*Config, error) {
	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return nil, fmt.Errorf("failed to parse environment config: %w", err)
	}

	// Backwards compatibility for integer second overrides
	if cfg.Query.TimeoutSeconds > 0 {
		cfg.Query.Timeout = time.Duration(cfg.Query.TimeoutSeconds) * time.Second
	}
	if cfg.Query.CacheTTLSeconds > 0 {
		cfg.Query.CacheTTL = time.Duration(cfg.Query.CacheTTLSeconds) * time.Second
	}

	// Validate S3 endpoint if specified
	if ep := strings.TrimSpace(cfg.S3.Endpoint); ep != "" {
		u, parseErr := url.Parse(ep)
		if parseErr != nil || (u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https") {
			return nil, fmt.Errorf("invalid S3_ENDPOINT %q: expected http:// or https:// URL", cfg.S3.Endpoint)
		}
	}

	// Ensure HTTP WriteTimeout always leaves headroom above Query.Timeout so 504/Arrow responses can flush cleanly.
	minWriteTimeout := cfg.Query.Timeout + 5*time.Second
	if cfg.WriteTimeout > 0 && cfg.WriteTimeout < minWriteTimeout {
		cfg.WriteTimeout = minWriteTimeout
	}

	return &cfg, nil
}
