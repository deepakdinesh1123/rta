package service

import (
	"context"
	"strings"
	"time"

	"github.com/deepakdinesh1123/rta/backend/internal/db"
)

// ServicesService manages discovered unique service names using the database layer.
type ServicesService struct {
	database db.DB
}

// NewServicesService initializes a new ServicesService with the configured database.
func NewServicesService(database db.DB) *ServicesService {
	return &ServicesService{
		database: database,
	}
}

// RecordService adds a service name and signal to the database.
func (s *ServicesService) RecordService(ctx context.Context, name string, signal string) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || trimmed == "unknown_service" {
		return
	}
	if s.database != nil {
		_ = s.database.RecordService(ctx, trimmed, signal, time.Now().UTC())
	}
}

// RecordServices adds a batch of service names and signal to the database.
func (s *ServicesService) RecordServices(ctx context.Context, names []string, signal string) {
	if len(names) == 0 {
		return
	}
	if s.database != nil {
		_ = s.database.RecordServices(ctx, names, signal, time.Now().UTC())
	}
}

// ListServices returns all known unique service names in alphabetical order from the database.
func (s *ServicesService) ListServices(ctx context.Context) []string {
	if s.database == nil {
		return []string{}
	}
	services, err := s.database.ListServices(ctx)
	if err != nil {
		return []string{}
	}
	return services
}

// ListServicesDetailed returns detailed service metadata from the database.
func (s *ServicesService) ListServicesDetailed(ctx context.Context) []db.ServiceRecord {
	if s.database == nil {
		return []db.ServiceRecord{}
	}
	records, err := s.database.ListServicesDetailed(ctx)
	if err != nil {
		return []db.ServiceRecord{}
	}
	return records
}
