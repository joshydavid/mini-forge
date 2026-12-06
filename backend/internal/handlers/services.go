// Package handlers is the reception desk: thin HTTP handlers that
// parse the request, call the store or cache, and write the reply.
package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/joshydavid/mini-forge/backend/internal/store"
)

// ServiceStore defines the store operations used by ServicesHandler.
type ServiceStore interface {
	Create(ctx context.Context, name, repoURL, ownerTeam string) (store.Service, error)
	List(ctx context.Context) ([]store.Service, error)
	LatestDeployment(ctx context.Context, serviceID int) (store.Deployment, error)
	GetByName(ctx context.Context, name string) (store.Service, error)
}

// Cache defines the cache operations used by the handlers.
type Cache interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string) error
	Del(ctx context.Context, key string) error
}

// ServicesHandler serves the three service endpoints.
type ServicesHandler struct {
	Store ServiceStore
	Cache Cache
}

const servicesListKey = "services:list"

// createRequest is the JSON body for POST /api/v1/services.
type createRequest struct {
	Name      string `json:"name"`
	RepoURL   string `json:"repo_url"`
	OwnerTeam string `json:"owner_team"`
}

// Create registers a new service.
func (h *ServicesHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}

	svc, err := h.Store.Create(r.Context(), req.Name, req.RepoURL, req.OwnerTeam)
	if err != nil {
		http.Error(w, "could not create service", http.StatusInternalServerError)
		return
	}

	// New service, so the old cached list is stale: throw the note away.
	_ = h.Cache.Del(r.Context(), servicesListKey)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(svc)
}

// serviceResponse is one service with its latest deployment folded in.
// The two extra fields are empty when the service has never been deployed.
type serviceResponse struct {
	store.Service
	LatestVersion string `json:"latest_version,omitempty"`
	LatestStatus  string `json:"latest_status,omitempty"`
}

// List returns every service with its latest deployment, from the sticky
// note when it's there.
func (h *ServicesHandler) List(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	if cached, err := h.Cache.Get(ctx, servicesListKey); err == nil {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(cached))
		return
	}

	services, err := h.Store.List(ctx)
	if err != nil {
		http.Error(w, "could not list services", http.StatusInternalServerError)
		return
	}

	out := make([]serviceResponse, 0, len(services))
	for _, svc := range services {
		resp := serviceResponse{Service: svc}
		if latest, err := h.Store.LatestDeployment(ctx, svc.ID); err == nil {
			resp.LatestVersion = latest.Version
			resp.LatestStatus = latest.Status
		}
		out = append(out, resp)
	}

	body, err := json.Marshal(out)
	if err != nil {
		http.Error(w, "could not encode services", http.StatusInternalServerError)
		return
	}
	_ = h.Cache.Set(ctx, servicesListKey, string(body))

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

// GetByName returns one service by name.
// func (h *ServicesHandler) GetByName(w http.ResponseWriter, r *http.Request) {
// 	svc, err := h.Store.GetByName(r.Context(), r.PathValue("name"))
// 	if err != nil {
// 		if errors.Is(err, pgx.ErrNoRows) {
// 			http.Error(w, "service not found", http.StatusNotFound)
// 			return
// 		}
// 		http.Error(w, "could not get service", http.StatusInternalServerError)
// 		return
// 	}

// 	w.Header().Set("Content-Type", "application/json")
// 	_ = json.NewEncoder(w).Encode(svc)
// }

// GetByName returns one service by name, with its latest deployment folded in.
func (h *ServicesHandler) GetByName(w http.ResponseWriter, r *http.Request) {
	svc, err := h.Store.GetByName(r.Context(), r.PathValue("name"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "service not found", http.StatusNotFound)
			return
		}
		http.Error(w, "could not get service", http.StatusInternalServerError)
		return
	}

	resp := serviceResponse{Service: svc}
	if latest, err := h.Store.LatestDeployment(r.Context(), svc.ID); err == nil {
		resp.LatestVersion = latest.Version
		resp.LatestStatus = latest.Status
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}
