package service

import (
	"bytes"
	"compress/gzip"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInvertedTimestampFilename_S3NaturalOrder(t *testing.T) {
	t1 := time.Date(2026, 11, 6, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 11, 6, 10, 5, 0, 0, time.UTC) // 5 minutes newer

	fn1 := invertedTimestampFilename("traces", t1)
	fn2 := invertedTimestampFilename("traces", t2)

	assert.True(t, strings.HasPrefix(fn1, "traces-"))
	assert.True(t, strings.HasPrefix(fn2, "traces-"))

	// S3 lists keys in ASCII lexicographical ascending order.
	// Since t2 is newer, fn2 MUST compare less than fn1 lexicographically,
	// ensuring S3 naturally returns the newest file first.
	assert.Less(t, fn2, fn1, "newer file must sort before older file in S3 lexicographical order")
}

func TestDecompressIfNeeded_GzipBombProtection(t *testing.T) {
	// Compress 100 KiB of zeros (~150 bytes compressed)
	var compressed bytes.Buffer
	gz := gzip.NewWriter(&compressed)
	_, err := gz.Write(make([]byte, 100*1024))
	require.NoError(t, err)
	require.NoError(t, gz.Close())

	// Decompressing with a 1 KiB limit must fail with ErrPayloadTooLarge
	_, err = decompressIfNeeded("gzip", compressed.Bytes(), 1024)
	assert.ErrorIs(t, err, ErrPayloadTooLarge)

	// Decompressing with a 128 KiB limit must succeed
	out, err := decompressIfNeeded("gzip", compressed.Bytes(), 128*1024)
	require.NoError(t, err)
	assert.Len(t, out, 100*1024)
}
