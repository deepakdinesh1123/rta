package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFooterCache(t *testing.T) {
	fc, err := NewFooterCache(5)
	require.NoError(t, err)
	require.NotNil(t, fc)

	path := "traces/traces-01.parquet"
	rangeHdr := "bytes=-4096"
	data := []byte("parquet-footer-metadata")

	// Initial get: miss
	val, ok := fc.Get(path, rangeHdr)
	assert.False(t, ok)
	assert.Nil(t, val)

	hits, misses, count := fc.Stats()
	assert.Equal(t, uint64(0), hits)
	assert.Equal(t, uint64(1), misses)
	assert.Equal(t, 0, count)

	// Set data
	fc.Set(path, rangeHdr, data)

	// Second get: hit
	val, ok = fc.Get(path, rangeHdr)
	assert.True(t, ok)
	assert.Equal(t, data, val)

	hits, misses, count = fc.Stats()
	assert.Equal(t, uint64(1), hits)
	assert.Equal(t, uint64(1), misses)
	assert.Equal(t, 1, count)
}

func TestIsLikelyFooterRequest(t *testing.T) {
	assert.False(t, IsLikelyFooterRequest("", 100000))
	assert.True(t, IsLikelyFooterRequest("bytes=-4096", 100000))
	assert.True(t, IsLikelyFooterRequest("bytes=95000-100000", 100000))
	assert.False(t, IsLikelyFooterRequest("bytes=0-1024", 100000))
}

