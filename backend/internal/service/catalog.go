package service

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/deepakdinesh1123/rta/backend/internal/repository"
)

const (
	defaultServiceCacheTTL = 5 * time.Minute
	defaultReadCacheTTL    = 30 * time.Second
	maxWriteCacheEntries   = 10000
)

// CatalogService manages discovered unique service names with in-memory TTL caching
// for both writes (ingestion throttling) and reads (fast API responses).
type CatalogService struct {
	database   repository.CatalogRepository
	writeTTL   time.Duration
	readTTL    time.Duration
	mu         sync.RWMutex
	writeCache map[string]time.Time

	// Read caches
	cachedServices   []string
	cachedServicesAt time.Time
	cachedDetailed   []repository.ServiceRecord
	cachedDetailedAt time.Time
}

// NewCatalogService initializes a new CatalogService with the configured database.
func NewCatalogService(database repository.CatalogRepository) *CatalogService {
	return &CatalogService{
		database:   database,
		writeTTL:   defaultServiceCacheTTL,
		readTTL:    defaultReadCacheTTL,
		writeCache: make(map[string]time.Time),
	}
}

// NewCatalogServiceWithTTL initializes CatalogService with custom write and read cache TTLs.
func NewCatalogServiceWithTTL(database repository.CatalogRepository, ttl time.Duration) *CatalogService {
	if ttl <= 0 {
		ttl = defaultServiceCacheTTL
	}
	return &CatalogService{
		database:   database,
		writeTTL:   ttl,
		readTTL:    ttl,
		writeCache: make(map[string]time.Time),
	}
}

// RecordService adds a service name and signal to the database if not recently cached.
func (s *CatalogService) RecordService(ctx context.Context, name string, signal string) {
	s.RecordServices(ctx, []string{name}, signal)
}

// RecordServices adds a batch of service names and signal to the database, skipping
// any service+signal combination that was already refreshed within writeTTL.
func (s *CatalogService) RecordServices(ctx context.Context, names []string, signal string) {
	if len(names) == 0 {
		return
	}

	sig := strings.ToLower(strings.TrimSpace(signal))
	now := time.Now().UTC()

	var toUpdate []string
	var cacheKeys []string
	seenInBatch := make(map[string]struct{}, len(names))

	s.mu.RLock()
	for _, raw := range names {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.EqualFold(trimmed, "unknown_service") {
			continue
		}

		cacheKey := strings.ToLower(trimmed) + ":" + sig
		if _, dup := seenInBatch[cacheKey]; dup {
			continue
		}
		seenInBatch[cacheKey] = struct{}{}

		lastSeen, exists := s.writeCache[cacheKey]
		if !exists || now.Sub(lastSeen) >= s.writeTTL {
			toUpdate = append(toUpdate, trimmed)
			cacheKeys = append(cacheKeys, cacheKey)
		}
	}
	s.mu.RUnlock()

	if len(toUpdate) == 0 {
		return
	}

	if s.database != nil {
		if err := s.database.RecordServices(ctx, toUpdate, sig, now); err != nil {
			// Do not cache failed writes so the next batch retries immediately.
			return
		}
	}

	s.mu.Lock()
	// Bound writeCache memory under high-cardinality service.name cardinality
	if len(s.writeCache)+len(cacheKeys) > maxWriteCacheEntries {
		for k, ts := range s.writeCache {
			if now.Sub(ts) >= s.writeTTL {
				delete(s.writeCache, k)
			}
		}
		// If still over cap after purging expired entries, reset cache to stay strictly bounded.
		if len(s.writeCache)+len(cacheKeys) > maxWriteCacheEntries {
			s.writeCache = make(map[string]time.Time, len(cacheKeys))
		}
	}
	for _, k := range cacheKeys {
		s.writeCache[k] = now
	}
	// Invalidate read caches so newly recorded services reflect immediately
	s.cachedServices = nil
	s.cachedDetailed = nil
	s.mu.Unlock()
}

// ListServices returns all known unique service names in alphabetical order, serving from
// in-memory cache when fresh to eliminate redundant database reads.
func (s *CatalogService) ListServices(ctx context.Context) []string {
	if s.database == nil {
		return []string{}
	}

	s.mu.RLock()
	if s.cachedServices != nil && time.Since(s.cachedServicesAt) < s.readTTL {
		result := make([]string, len(s.cachedServices))
		copy(result, s.cachedServices)
		s.mu.RUnlock()
		return result
	}
	s.mu.RUnlock()

	services, err := s.database.ListServices(ctx)
	if err != nil {
		return []string{}
	}

	s.mu.Lock()
	s.cachedServices = make([]string, len(services))
	copy(s.cachedServices, services)
	s.cachedServicesAt = time.Now().UTC()
	s.mu.Unlock()

	result := make([]string, len(services))
	copy(result, services)
	return result
}

// ListServicesDetailed returns detailed service metadata, serving from in-memory cache when fresh.
func (s *CatalogService) ListServicesDetailed(ctx context.Context) []repository.ServiceRecord {
	if s.database == nil {
		return []repository.ServiceRecord{}
	}

	s.mu.RLock()
	if s.cachedDetailed != nil && time.Since(s.cachedDetailedAt) < s.readTTL {
		result := make([]repository.ServiceRecord, len(s.cachedDetailed))
		copy(result, s.cachedDetailed)
		s.mu.RUnlock()
		return result
	}
	s.mu.RUnlock()

	records, err := s.database.ListServicesDetailed(ctx)
	if err != nil {
		return []repository.ServiceRecord{}
	}

	s.mu.Lock()
	s.cachedDetailed = make([]repository.ServiceRecord, len(records))
	copy(s.cachedDetailed, records)
	s.cachedDetailedAt = time.Now().UTC()
	s.mu.Unlock()

	result := make([]repository.ServiceRecord, len(records))
	copy(result, records)
	return result
}
