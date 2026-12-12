// Command server is the Mini-Forge API: health check plus the
// service endpoints, backed by Postgres and a Redis cache.
package main

import (
	"context"
	"encoding/json"
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/joho/godotenv"
	"github.com/joshydavid/mini-forge/backend/internal/cache"
	"github.com/joshydavid/mini-forge/backend/internal/deployer"
	"github.com/joshydavid/mini-forge/backend/internal/handlers"
	"github.com/joshydavid/mini-forge/backend/internal/middleware"
	"github.com/joshydavid/mini-forge/backend/internal/store"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	_ = godotenv.Load()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL is not set")
	}
	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "localhost:6379"
	}

	ctx := context.Background()
	st, err := store.New(ctx, dbURL)
	if err != nil {
		log.Fatalf("could not connect to postgres: %v", err)
	}
	c := cache.New(redisAddr)
	svc := &handlers.ServicesHandler{Store: st, Cache: c}

	registry := os.Getenv("MINI_FORGE_REGISTRY")
	if registry == "" {
		registry = "localhost:5000"
	}

	deps := &handlers.DeploymentsHandler{
		Store: st,
		Cache: c,
		Deployer: &deployer.Deployer{
			ChartPath:   "charts/service",
			ServicesDir: "services",
			Registry:    registry,
			Breaker:     deployer.NewCircuitBreaker(3, 30*time.Second),
		},
	}

	mux := newRouter(svc, deps)
	slog.Info("listening", "addr", ":8080")
	log.Fatal(http.ListenAndServe(":8080", middleware.Logging(mux)))
}

func newRouter(svc *handlers.ServicesHandler, deps *handlers.DeploymentsHandler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	api := http.NewServeMux()
	api.HandleFunc("POST /api/v1/services", svc.Create)
	api.HandleFunc("GET /api/v1/services", svc.List)
	api.HandleFunc("GET /api/v1/services/{name}", svc.GetByName)
	api.HandleFunc("POST /api/v1/services/{name}/deployments", deps.Create)
	api.HandleFunc("GET /api/v1/services/{name}/deployments", deps.List)

	mux.Handle("/api/v1/", middleware.RequireTeam(api))
	mux.Handle("/metrics", promhttp.Handler())
	return mux
}
