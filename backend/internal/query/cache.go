package query

import (
	"container/list"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

// CachedResult represents a stored query execution result.
type CachedResult struct {
	Data        []byte
	RowCount    int64
	ContentType string
	ExpiresAt   time.Time
	SizeBytes   int64
}

type cacheEntry struct {
	key    string
	result CachedResult
}

// ResultCache is a thread-safe, memory-bounded LRU cache with TTL.
type ResultCache struct {
	mu         sync.Mutex
	maxBytes   int64
	curBytes   int64
	defaultTTL time.Duration
	items      map[string]*list.Element
	evictList  *list.List
}

// NewResultCache creates a ResultCache with capacity and default TTL.
func NewResultCache(maxBytes int64, defaultTTL time.Duration) *ResultCache {
	if maxBytes <= 0 {
		maxBytes = 64 * 1024 * 1024 // 64MB
	}
	if defaultTTL <= 0 {
		defaultTTL = 15 * time.Second
	}
	return &ResultCache{
		maxBytes:   maxBytes,
		defaultTTL: defaultTTL,
		items:      make(map[string]*list.Element),
		evictList:  list.New(),
	}
}

// GenerateKey computes a SHA256 hex string from query components.
func GenerateKey(endpoint string, query string, params string) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%s|%s|%s", endpoint, query, params)
	return hex.EncodeToString(h.Sum(nil))
}

// Get looks up a cached result.
func (c *ResultCache) Get(key string) (*CachedResult, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	elem, found := c.items[key]
	if !found {
		return nil, false
	}

	entry := elem.Value.(*cacheEntry)
	if time.Now().After(entry.result.ExpiresAt) {
		c.removeElement(elem)
		return nil, false
	}

	c.evictList.MoveToFront(elem)
	res := entry.result
	return &res, true
}

// Set stores a result in the cache, evicting LRU items if capacity is exceeded.
func (c *ResultCache) Set(key string, data []byte, rowCount int64, contentType string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	size := int64(len(data))
	if size > c.maxBytes {
		return // single item larger than entire cache
	}

	// Remove old item if present
	if elem, exists := c.items[key]; exists {
		c.removeElement(elem)
	}

	// Evict to make room
	for c.curBytes+size > c.maxBytes && c.evictList.Len() > 0 {
		oldest := c.evictList.Back()
		if oldest != nil {
			c.removeElement(oldest)
		}
	}

	res := CachedResult{
		Data:        data,
		RowCount:    rowCount,
		ContentType: contentType,
		ExpiresAt:   time.Now().Add(c.defaultTTL),
		SizeBytes:   size,
	}

	elem := c.evictList.PushFront(&cacheEntry{
		key:    key,
		result: res,
	})
	c.items[key] = elem
	c.curBytes += size
}

func (c *ResultCache) removeElement(elem *list.Element) {
	c.evictList.Remove(elem)
	entry := elem.Value.(*cacheEntry)
	delete(c.items, entry.key)
	c.curBytes -= entry.result.SizeBytes
}
