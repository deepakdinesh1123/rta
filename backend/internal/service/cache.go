package service

import (
	"fmt"
	"strings"
	"sync/atomic"

	lru "github.com/hashicorp/golang-lru/v2"
)

// FooterCache defines an in-memory LRU cache for Parquet metadata footers.
type FooterCache struct {
	cache    *lru.Cache[string, []byte]
	hits     uint64
	misses   uint64
}

// NewFooterCache initializes an LRU cache with the specified capacity.
func NewFooterCache(capacity int) (*FooterCache, error) {
	if capacity <= 0 {
		capacity = 500
	}
	c, err := lru.New[string, []byte](capacity)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize footer cache: %w", err)
	}
	return &FooterCache{cache: c}, nil
}

func cacheKey(path, rangeHeader string) string {
	return path + "::" + strings.TrimSpace(rangeHeader)
}

// Get retrieves cached footer bytes.
func (fc *FooterCache) Get(path, rangeHeader string) ([]byte, bool) {
	key := cacheKey(path, rangeHeader)
	val, ok := fc.cache.Get(key)
	if ok {
		atomic.AddUint64(&fc.hits, 1)
		return val, true
	}
	atomic.AddUint64(&fc.misses, 1)
	return nil, false
}

// Set stores footer bytes in the cache.
func (fc *FooterCache) Set(path, rangeHeader string, data []byte) {
	key := cacheKey(path, rangeHeader)
	// Clone data to avoid retaining volatile buffers
	copied := make([]byte, len(data))
	copy(copied, data)
	fc.cache.Add(key, copied)
}

// Stats returns the number of hits, misses, and current item count.
func (fc *FooterCache) Stats() (hits, misses uint64, count int) {
	return atomic.LoadUint64(&fc.hits), atomic.LoadUint64(&fc.misses), fc.cache.Len()
}

// IsLikelyFooterRequest returns true if the HTTP Range header indicates a tail read.
// Standard Parquet readers (including DuckDB-Wasm) read either the last N bytes (e.g. Range: bytes=-4096)
// or the exact footer offset at the end of the file.
func IsLikelyFooterRequest(rangeHeader string, contentLength int64) bool {
	if rangeHeader == "" {
		return false
	}
	trimmed := strings.TrimPrefix(rangeHeader, "bytes=")
	// Suffix range (e.g. bytes=-4096)
	if strings.HasPrefix(trimmed, "-") {
		return true
	}
	// Small chunk near the end of file (within last 64KB)
	parts := strings.Split(trimmed, "-")
	if len(parts) == 2 && contentLength > 0 {
		var start int64
		if n, err := fmt.Sscanf(parts[0], "%d", &start); err == nil && n == 1 {
			if contentLength-start <= 65536 {
				return true
			}
		}
	}
	return false
}

