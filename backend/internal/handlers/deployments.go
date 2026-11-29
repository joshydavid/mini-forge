package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/joshydavid/mini-forge/backend/internal/cache"
	"github.com/joshydavid/mini-forge/backend/internal/store"
)

// DeploymentsHandler serves deployment endpoints.
type DeploymentsHandler struct {
	Store *store.Store
	Cache *cache.Cache
}

type createDeploymentRequest struct {
	Version    string `json:"version"`
	DeployedBy string `json:"deployed_by"`
}

// Create records a deployment for a service, starting as deploying.
// Send Idempotency-Key header to make retries safe: the same key returns
// the original deployment instead of creating a duplicate.
func (h *DeploymentsHandler) Create(w http.ResponseWriter, r *http.Request) {
	svc, err := h.Store.GetByName(r.Context(), r.PathValue("name"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, `{"error": "service not found"}`, http.StatusNotFound)
			return
		}
		http.Error(w, `{"error": "could not get service"}`, http.StatusInternalServerError)
		return
	}
	var req createDeploymentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error": "invalid request body"}`, http.StatusBadRequest)
		return
	}
	if req.Version == "" || req.DeployedBy == "" {
		http.Error(w, `{"error": "version and deployed_by are required"}`, http.StatusBadRequest)
		return
	}
	dep, err := h.Store.CreateDeployment(r.Context(), svc.ID, req.Version, req.DeployedBy, r.Header.Get("Idempotency-Key"))
	if err != nil {
		http.Error(w, `{"error": "could not create deployment"}`, http.StatusInternalServerError)
		return
	}
	// A new deployment changes the folded list, so drop the cached copy.
	_ = h.Cache.Del(r.Context(), servicesListKey)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(dep)
}

// List returns a service's deployments, newest first.
func (h *DeploymentsHandler) List(w http.ResponseWriter, r *http.Request) {
	svc, err := h.Store.GetByName(r.Context(), r.PathValue("name"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, `{"error": "service not found"}`, http.StatusNotFound)
			return
		}
		http.Error(w, `{"error": "could not get service"}`, http.StatusInternalServerError)
		return
	}
	deps, err := h.Store.ListDeployments(r.Context(), svc.ID)
	if err != nil {
		http.Error(w, `{"error": "could not list deployments"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(deps)
}
