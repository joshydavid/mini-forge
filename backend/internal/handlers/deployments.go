package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/joshydavid/mini-forge/backend/internal/store"
)

// DeploymentStore defines the store operations used by DeploymentsHandler.
type DeploymentStore interface {
	GetByName(ctx context.Context, name string) (store.Service, error)
	CreateDeployment(ctx context.Context, serviceID int, version, deployedBy, idempotencyKey string) (store.Deployment, error)
	ListDeployments(ctx context.Context, serviceID int) ([]store.Deployment, error)
	UpdateDeploymentStatus(ctx context.Context, id int, status string) error
}

// Deployer defines the rollout operation triggered by DeploymentsHandler.
type Deployer interface {
	Deploy(ctx context.Context, team, name, version string) error
}

// DeploymentsHandler serves deployment endpoints.
type DeploymentsHandler struct {
	Store    DeploymentStore
	Cache    Cache
	Deployer Deployer

	mu       sync.Mutex
	locks    map[string]*sync.Mutex
	inFlight map[string]bool
}

type createDeploymentRequest struct {
	Version    string `json:"version"`
	DeployedBy string `json:"deployed_by"`
}

var versionRe = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

func validVersion(v string) bool {
	return versionRe.MatchString(v)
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

	if !validVersion(req.Version) {
		http.Error(w, `{"error": "Version must be in the form vX.Y.Z, e.g. v1.0.0"}`, http.StatusBadRequest)
		return
	}

	h.mu.Lock()
	if h.inFlight == nil {
		h.inFlight = make(map[string]bool)
	}
	queued := h.inFlight[svc.Name]
	if !queued {
		h.inFlight[svc.Name] = true
	}
	h.mu.Unlock()

	dep, err := h.Store.CreateDeployment(r.Context(), svc.ID, req.Version, req.DeployedBy, r.Header.Get("Idempotency-Key"))
	if err != nil {
		h.mu.Lock()
		delete(h.inFlight, svc.Name)
		h.mu.Unlock()
		http.Error(w, `{"error": "could not create deployment"}`, http.StatusInternalServerError)
		return
	}

	// Show "queued" in the list, not just in the response.
	if queued {
		_ = h.Store.UpdateDeploymentStatus(r.Context(), dep.ID, "queued")
		dep.Status = "queued"
	}

	// A new deployment changes the folded list, so drop the cached copy.
	_ = h.Cache.Del(r.Context(), servicesListKey)

	// Fire the real rollout in the background: the HTTP request
	// returns 201 immediately, the worker flips the row later.
	// Only for a fresh deploying row — a retry returning an
	// already-healthy deployment must not re-deploy.
	if dep.Status == "deploying" || dep.Status == "queued" {
		go h.runDeploy(svc.OwnerTeam, svc.Name, req.Version, dep.ID)
	} else {
		// Idempotent retry: no worker will run, so clear inFlight.
		h.mu.Lock()
		delete(h.inFlight, svc.Name)
		h.mu.Unlock()
	}

	w.Header().Set("Content-Type", "application/json")
	if queued {
		w.WriteHeader(http.StatusAccepted) // 202
	} else {
		w.WriteHeader(http.StatusCreated) // 201
	}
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

func (h *DeploymentsHandler) runDeploy(team, serviceName, version string, deploymentID int) {
	lock := h.lockFor(serviceName)
	lock.Lock()
	defer lock.Unlock()

	defer func() {
		h.mu.Lock()
		delete(h.inFlight, serviceName)
		h.mu.Unlock()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	_ = h.Store.UpdateDeploymentStatus(ctx, deploymentID, "deploying")

	status := "healthy"
	if err := h.Deployer.Deploy(ctx, team, serviceName, version); err != nil {
		log.Printf("deploy %s %s failed: %v", serviceName, version, err)
		status = "failed"
	}
	if err := h.Store.UpdateDeploymentStatus(ctx, deploymentID, status); err != nil {
		log.Printf("update deployment %d status: %v", deploymentID, err)
		return
	}
	_ = h.Cache.Del(ctx, servicesListKey)
}

func (h *DeploymentsHandler) lockFor(service string) *sync.Mutex {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.locks == nil {
		h.locks = make(map[string]*sync.Mutex)
	}
	if _, ok := h.locks[service]; !ok {
		h.locks[service] = &sync.Mutex{}
	}
	return h.locks[service]
}
