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
func NewRouter(server *handler.Server, allowedOrigins ...string) http.Handler {
	r := chi.NewRouter()

	// Global Middleware
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	origins := allowedOrigins
	if len(origins) == 0 {
		origins = []string{"*"}
	}

	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   origins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "Origin", "User-Agent"},
		ExposedHeaders:   []string{"Content-Length", "X-RTA-Row-Count", "X-RTA-Cache"},
		AllowCredentials: false,
		MaxAge:           300,
	}))

	// Register OpenAPI 3.1 Contract Handlers
	api.HandlerFromMux(server, r)

	return r
}

