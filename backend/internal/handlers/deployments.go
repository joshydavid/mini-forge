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
	"github.com/joshydavid/mini-forge/backend/internal/deployer"
	"github.com/joshydavid/mini-forge/backend/internal/store"
)

// DeploymentStore defines the store operations used by DeploymentsHandler.
type DeploymentStore interface {
	GetByName(ctx context.Context, name string) (store.Service, error)
	CreateDeployment(ctx context.Context, serviceID int, version, deployedBy, idempotencyKey, initialStatus string) (store.Deployment, bool, error)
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

	queues sync.Map // service ID -> *deploymentQueue
}

// Each service has one FIFO and at most one worker. The first job stays in
// the queue until it finishes, so concurrent submissions see it as active.
type deploymentQueue struct {
	mu   sync.Mutex
	jobs []store.Deployment
}

type createDeploymentRequest struct {
	Version    string `json:"version"`
	DeployedBy string `json:"deployed_by"`
}

var versionRe = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

func validVersion(v string) bool {
	return versionRe.MatchString(v)
}

// Create records a deployment as deploying or queued for a busy service.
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

	dep, created, err := h.enqueue(r.Context(), svc, req, r.Header.Get("Idempotency-Key"))
	if err != nil {
		http.Error(w, `{"error": "could not create deployment"}`, http.StatusInternalServerError)
		return
	}
	if created {
		_ = h.Cache.Del(r.Context(), servicesListKey)
	} else {
		if dep.ServiceID != svc.ID || dep.Version != req.Version || dep.DeployedBy != req.DeployedBy {
			http.Error(w, `{"error": "idempotency key already used for a different deployment"}`, http.StatusConflict)
			return
		}
		w.Header().Set("Idempotency-Replayed", "true")
	}
	w.Header().Set("Content-Type", "application/json")
	if !created {
		w.WriteHeader(http.StatusOK)
	} else if dep.Status == "queued" {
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

func (h *DeploymentsHandler) enqueue(ctx context.Context, svc store.Service, req createDeploymentRequest, key string) (store.Deployment, bool, error) {
	value, _ := h.queues.LoadOrStore(svc.ID, &deploymentQueue{})
	q := value.(*deploymentQueue)
	// Serialize the insert and enqueue for this service only. The insert
	// result, not the status of an existing row, decides who starts work.
	q.mu.Lock()
	defer q.mu.Unlock()
	initialStatus := "deploying"
	if len(q.jobs) > 0 {
		initialStatus = "queued"
	}
	dep, created, err := h.Store.CreateDeployment(ctx, svc.ID, req.Version, req.DeployedBy, key, initialStatus)
	if err != nil || !created {
		return dep, created, err
	}
	q.jobs = append(q.jobs, dep)
	if len(q.jobs) == 1 {
		go h.processQueue(svc, q, dep)
	}
	return dep, true, nil
}

func (h *DeploymentsHandler) processQueue(svc store.Service, q *deploymentQueue, dep store.Deployment) {
	for {
		h.runDeploy(svc, dep)
		q.mu.Lock()
		q.jobs = q.jobs[1:]
		if len(q.jobs) == 0 {
			q.jobs = nil
			q.mu.Unlock()
			return
		}
		dep = q.jobs[0]
		q.mu.Unlock()
	}
}

func (h *DeploymentsHandler) runDeploy(svc store.Service, dep store.Deployment) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	if dep.Status == "queued" {
		if err := h.Store.UpdateDeploymentStatus(ctx, dep.ID, "deploying"); err != nil {
			log.Printf("mark deployment %d deploying: %v", dep.ID, err)
		}
		_ = h.Cache.Del(ctx, servicesListKey)
	}
	status := "healthy"
	if err := h.Deployer.Deploy(ctx, svc.OwnerTeam, svc.Name, dep.Version); err != nil {
		log.Printf("deploy %s %s failed: %v", svc.Name, dep.Version, err)
		switch {
		case errors.Is(err, deployer.ErrRollbackFailed):
			status = "rollback_failed"
		case errors.Is(err, deployer.ErrRolledBack):
			status = "rolled_back"
		default:
			status = "failed"
		}
	}
	// A rollout timeout must not prevent recording its outcome.
	finishCtx, finishCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer finishCancel()
	if err := h.Store.UpdateDeploymentStatus(finishCtx, dep.ID, status); err != nil {
		log.Printf("update deployment %d status: %v", dep.ID, err)
		return
	}
	_ = h.Cache.Del(finishCtx, servicesListKey)
}
