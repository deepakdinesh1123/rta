package config

import (
	"os"
	"strconv"
	"time"
)

// Config represents server configuration loaded from environment variables.
type Config struct {
	Host            string
	Port            int
	SpoolDir        string
	OutputDir       string
	Compression     string
	FooterCacheSize int

	S3 struct {
		Endpoint       string
		Bucket         string
		Region         string
		ForcePathStyle bool
		AccessKeyID     string
		SecretAccessKey string
	}

	DB struct {
		Driver string
		DSN    string
	}

	ReadTimeout  time.Duration
	WriteTimeout time.Duration
}

// LoadConfig loads configuration from environment variables with sensible defaults.
func LoadConfig() *Config {
	cfg := &Config{
		Host:            getEnv("HOST", "0.0.0.0"),
		Port:            getEnvAsInt("PORT", 8080),
		SpoolDir:        getEnv("SPOOL_DIRECTORY", "/tmp/rta/spool"),
		OutputDir:       getEnv("OUTPUT_DIRECTORY", "/tmp/rta/output"),
		Compression:     getEnv("COMPRESSION", "snappy"),
		FooterCacheSize: getEnvAsInt("FOOTER_CACHE_SIZE", 500),
		ReadTimeout:     15 * time.Second,
		WriteTimeout:    30 * time.Second,
	}

	cfg.S3.Endpoint = getEnv("S3_ENDPOINT", "http://127.0.0.1:8333")
	cfg.S3.Bucket = getEnv("S3_BUCKET", "rta-telemetry")
	cfg.S3.Region = getEnv("S3_REGION", "us-east-1")
	cfg.S3.ForcePathStyle = getEnvAsBool("S3_FORCE_PATH_STYLE", true)
	cfg.S3.AccessKeyID = getEnv("AWS_ACCESS_KEY_ID", "any")
	cfg.S3.SecretAccessKey = getEnv("AWS_SECRET_ACCESS_KEY", "any")

	cfg.DB.Driver = getEnv("DB_DRIVER", "sqlite")
	cfg.DB.DSN = getEnv("DB_DSN", "data/rta.db")

	return cfg
}

func getEnv(key, defaultVal string) string {
	if val, ok := os.LookupEnv(key); ok && val != "" {
		return val
	}
	return defaultVal
}

func getEnvAsInt(key string, defaultVal int) int {
	valStr := getEnv(key, "")
	if val, err := strconv.Atoi(valStr); err == nil {
		return val
	}
	return defaultVal
}

func getEnvAsBool(key string, defaultVal bool) bool {
	valStr := getEnv(key, "")
	if val, err := strconv.ParseBool(valStr); err == nil {
		return val
	}
	return defaultVal
}

