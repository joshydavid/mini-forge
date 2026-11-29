// Package handlers is the reception desk: thin HTTP handlers that
// parse the request, call the store or cache, and write the reply.
package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/joshydavid/mini-forge/backend/internal/cache"
	"github.com/joshydavid/mini-forge/backend/internal/store"
)

// ServicesHandler serves the three service endpoints.
type ServicesHandler struct {
	Store *store.Store
	Cache *cache.Cache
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

// List returns every service, from the sticky note when it's there.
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

	body, err := json.Marshal(services)
	if err != nil {
		http.Error(w, "could not encode services", http.StatusInternalServerError)
		return
	}
	_ = h.Cache.Set(ctx, servicesListKey, string(body))

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

// GetByName returns one service by name.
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

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(svc)
}
