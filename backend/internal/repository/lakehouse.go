package repository

import "context"

// LakehouseRepository defines the repository contract for DuckLake lakehouse tables.
type LakehouseRepository interface {
	Close() error
	CommitParquet(ctx context.Context, signal, stagedParquetPath string) error
	EstimateScanBytes(ctx context.Context, signal string, services []string, startNano, endNano int64) (int64, error)
}
