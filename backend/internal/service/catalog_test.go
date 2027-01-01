package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/deepakdinesh1123/rta/backend/internal/repository"
	"github.com/stretchr/testify/assert"
)

type mockDB struct {
	mu            sync.Mutex
	recordCalls   int
	listCalls     int
	detailedCalls int
	recordedData  map[string][]string
	mockServices  []string
	mockDetailed  []repository.ServiceRecord
}

func newMockDB() *mockDB {
	return &mockDB{
		recordedData: make(map[string][]string),
		mockServices: []string{"auth-service", "order-service"},
		mockDetailed: []repository.ServiceRecord{
			{Name: "auth-service", HasTraces: true},
			{Name: "order-service", HasMetrics: true},
		},
	}
}

func (m *mockDB) Close() error   { return nil }
func (m *mockDB) Driver() string { return "mock" }
func (m *mockDB) Ping(ctx context.Context) error {
	return nil
}

func (m *mockDB) RecordService(ctx context.Context, name string, signal string, timestamp time.Time) error {
	return m.RecordServices(ctx, []string{name}, signal, timestamp)
}

func (m *mockDB) RecordServices(ctx context.Context, names []string, signal string, timestamp time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.recordCalls++
	m.recordedData[signal] = append(m.recordedData[signal], names...)
	return nil
}

func (m *mockDB) ListServices(ctx context.Context) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.listCalls++
	return m.mockServices, nil
}

func (m *mockDB) ListServicesDetailed(ctx context.Context) ([]repository.ServiceRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.detailedCalls++
	return m.mockDetailed, nil
}

func TestCatalogService_WriteCaching(t *testing.T) {
	mock := newMockDB()
	svc := NewCatalogServiceWithTTL(mock, 100*time.Millisecond)

	ctx := context.Background()

	// 1. First call: records to database
	svc.RecordService(ctx, "order-service", "traces")
	assert.Equal(t, 1, mock.recordCalls)

	// 2. Immediate calls with same service and signal: should hit in-memory cache and skip DB
	for i := 0; i < 100; i++ {
		svc.RecordService(ctx, "order-service", "traces")
	}
	assert.Equal(t, 1, mock.recordCalls, "Expected 0 extra DB calls due to in-memory caching")

	// 3. Different signal for same service: should record to database
	svc.RecordService(ctx, "order-service", "metrics")
	assert.Equal(t, 2, mock.recordCalls, "Expected DB call for new signal")

	// 4. Batch of services with duplicate and known names
	svc.RecordServices(ctx, []string{"order-service", "payment-service", "unknown_service", ""}, "traces")
	assert.Equal(t, 3, mock.recordCalls, "Expected DB call only for payment-service")

	// 5. After TTL expires: should refresh DB
	time.Sleep(150 * time.Millisecond)
	svc.RecordService(ctx, "order-service", "traces")
	assert.Equal(t, 4, mock.recordCalls, "Expected DB call after cache TTL expiration")
}

func TestCatalogService_ReadCaching(t *testing.T) {
	mock := newMockDB()
	svc := NewCatalogServiceWithTTL(mock, 100*time.Millisecond)
	ctx := context.Background()

	// 1. First ListServices call queries DB
	res := svc.ListServices(ctx)
	assert.ElementsMatch(t, []string{"auth-service", "order-service"}, res)
	assert.Equal(t, 1, mock.listCalls)

	// 2. Subsequent 50 calls hit in-memory read cache without querying DB
	for i := 0; i < 50; i++ {
		cached := svc.ListServices(ctx)
		assert.Equal(t, res, cached)
	}
	assert.Equal(t, 1, mock.listCalls, "Expected 0 extra DB calls due to read cache")

	// 3. First ListServicesDetailed call queries DB
	det := svc.ListServicesDetailed(ctx)
	assert.Len(t, det, 2)
	assert.Equal(t, 1, mock.detailedCalls)

	// 4. Subsequent 50 calls hit in-memory read cache
	for i := 0; i < 50; i++ {
		cachedDet := svc.ListServicesDetailed(ctx)
		assert.Equal(t, det, cachedDet)
	}
	assert.Equal(t, 1, mock.detailedCalls, "Expected 0 extra detailed DB calls due to read cache")

	// 5. Invalidation on new service write: writing a new service invalidates read cache
	svc.RecordService(ctx, "new-gateway", "traces")
	mock.mu.Lock()
	mock.mockServices = append(mock.mockServices, "new-gateway")
	mock.mu.Unlock()

	// Read cache should be invalidated, querying DB immediately
	updated := svc.ListServices(ctx)
	assert.Contains(t, updated, "new-gateway")
	assert.Equal(t, 2, mock.listCalls, "Expected DB query after write invalidation")
}
