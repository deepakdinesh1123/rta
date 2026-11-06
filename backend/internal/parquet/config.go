package parquet

// StorageConfig defines object storage configuration (SeaweedFS / AWS S3).
type StorageConfig struct {
	// Enabled specifies whether to upload completed Parquet files to S3.
	Enabled bool `json:"enabled"`

	// Endpoint is the S3 API endpoint URL (e.g. http://127.0.0.1:8333 for SeaweedFS).
	Endpoint string `json:"endpoint"`

	// Bucket is the destination S3 bucket name.
	Bucket string `json:"bucket"`

	// Region is the S3 bucket region (default "us-east-1").
	Region string `json:"region"`

	// ForcePathStyle forces path-style S3 URLs (required for SeaweedFS and MinIO).
	ForcePathStyle bool `json:"force_path_style"`

	// Prefix is the key prefix for uploaded files (e.g. "traces/").
	Prefix string `json:"prefix"`
}

