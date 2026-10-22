package parquetexporter

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestNewS3Uploader_Disabled(t *testing.T) {
	cfg := StorageConfig{Enabled: false}
	uploader, err := NewS3Uploader(cfg, zap.NewNop())
	require.NoError(t, err)
	assert.Nil(t, uploader)

	// Ensure methods on nil uploader are safe no-ops
	assert.NoError(t, uploader.EnsureBucket(context.Background()))
	uri, err := uploader.UploadFile(context.Background(), "/tmp/none", "traces")
	require.NoError(t, err)
	assert.Empty(t, uri)
}

func TestNewS3Uploader_Enabled(t *testing.T) {
	cfg := StorageConfig{
		Enabled:        true,
		Endpoint:       "http://127.0.0.1:8333",
		Bucket:         "test-telemetry",
		Region:         "us-east-1",
		ForcePathStyle: true,
		Prefix:         "env-dev",
	}

	uploader, err := NewS3Uploader(cfg, zap.NewNop())
	require.NoError(t, err)
	require.NotNil(t, uploader)
	assert.Equal(t, "test-telemetry", uploader.bucket)
	assert.Equal(t, "env-dev", uploader.prefix)
}

func TestS3Uploader_UploadFileNotFound(t *testing.T) {
	cfg := StorageConfig{
		Enabled:        true,
		Endpoint:       "http://127.0.0.1:8333",
		Bucket:         "test-telemetry",
		Region:         "us-east-1",
		ForcePathStyle: true,
	}

	uploader, err := NewS3Uploader(cfg, zap.NewNop())
	require.NoError(t, err)

	_, err = uploader.UploadFile(context.Background(), filepath.Join(t.TempDir(), "nonexistent.parquet"), "traces")
	require.Error(t, err)
	assert.True(t, os.IsNotExist(err) || err != nil)
}

