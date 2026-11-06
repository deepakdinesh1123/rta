package router

import (
	"net/http"

	"github.com/deepakdinesh1123/rta/backend/internal/api"
	"github.com/deepakdinesh1123/rta/backend/internal/handler"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

// NewRouter constructs the Chi router with middleware and oapi-codegen generated route mappings.
func NewRouter(server *handler.Server) http.Handler {
	r := chi.NewRouter()

	// Global Middleware
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	// Permissive CORS for development & browser DuckDB-Wasm access
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: []string{"*"},
		AllowedMethods: []string{"GET", "POST", "PUT", "DELETE", "OPTIONS", "HEAD"},
		AllowedHeaders: []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token", "Range", "Origin", "User-Agent"},
		ExposedHeaders: []string{"Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified", "X-Cache"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	// Register OpenAPI 3.1 Contract Handlers
	api.HandlerFromMux(server, r)

	// Wildcard storage handler for nested paths (e.g. /api/v1/storage/traces/year=2026/...)
	r.Get("/api/v1/storage/*", func(w http.ResponseWriter, r *http.Request) {
		path := chi.URLParam(r, "*")
		var rangePtr *string
		if rh := r.Header.Get("Range"); rh != "" {
			rangePtr = &rh
		}
		server.GetStorageObject(w, r, path, api.GetStorageObjectParams{Range: rangePtr})
	})
	r.Head("/api/v1/storage/*", func(w http.ResponseWriter, r *http.Request) {
		path := chi.URLParam(r, "*")
		var rangePtr *string
		if rh := r.Header.Get("Range"); rh != "" {
			rangePtr = &rh
		}
		server.GetStorageObject(w, r, path, api.GetStorageObjectParams{Range: rangePtr})
	})

	return r
}

