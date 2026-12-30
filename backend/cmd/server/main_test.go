package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/joshydavid/mini-forge/backend/internal/handlers"
	"github.com/joshydavid/mini-forge/backend/internal/store"
)

type stubStore struct {
	svc store.Service
}

func (s *stubStore) Create(_ context.Context, name, repoURL, ownerTeam string) (store.Service, error) {
	return store.Service{ID: 1, Name: name, RepoURL: repoURL, OwnerTeam: ownerTeam}, nil
}

func (s *stubStore) List(_ context.Context) ([]store.Service, error) {
	return []store.Service{s.svc}, nil
}

func (s *stubStore) LatestDeployment(_ context.Context, _ int) (store.Deployment, error) {
	return store.Deployment{}, pgx.ErrNoRows
}

func (s *stubStore) GetByName(_ context.Context, name string) (store.Service, error) {
	if name == s.svc.Name {
		return s.svc, nil
	}
	return store.Service{}, pgx.ErrNoRows
}

func (s *stubStore) CreateDeployment(_ context.Context, serviceID int, version, deployedBy, _, status string) (store.Deployment, bool, error) {
	return store.Deployment{ID: 9, ServiceID: serviceID, Version: version, Status: status, DeployedBy: deployedBy}, true, nil
}

func (s *stubStore) ListDeployments(_ context.Context, _ int) ([]store.Deployment, error) {
	return []store.Deployment{}, nil
}

func (s *stubStore) UpdateDeploymentStatus(_ context.Context, _ int, _ string) error {
	return nil
}

type stubCache struct{}

func (stubCache) Get(_ context.Context, _ string) (string, error) { return "", errors.New("miss") }
func (stubCache) Set(_ context.Context, _, _ string) error        { return nil }
func (stubCache) Del(_ context.Context, _ string) error           { return nil }

type stubDeployer struct{}

func (stubDeployer) Deploy(_ context.Context, _, _, _ string) error { return nil }

func TestNewRouter(t *testing.T) {
	st := &stubStore{svc: store.Service{ID: 1, Name: "checkout", OwnerTeam: "Platform"}}
	svc := &handlers.ServicesHandler{Store: st, Cache: stubCache{}}
	deps := &handlers.DeploymentsHandler{Store: st, Cache: stubCache{}, Deployer: stubDeployer{}}
	router := newRouter(svc, deps)

	tests := []struct {
		name       string
		method     string
		path       string
		teamHeader string
		body       string
		wantStatus int
		wantSub    string
	}{
		{
			name:       "healthz succeeds without X-Team header",
			method:     http.MethodGet,
			path:       "/healthz",
			wantStatus: http.StatusOK,
			wantSub:    `"status":"ok"`,
		},
		{
			name:       "api route rejects missing X-Team header",
			method:     http.MethodGet,
			path:       "/api/v1/services",
			wantStatus: http.StatusUnauthorized,
			wantSub:    "missing X-Team header",
		},
		{
			name:       "api services list succeeds with X-Team",
			method:     http.MethodGet,
			path:       "/api/v1/services",
			teamHeader: "platform",
			wantStatus: http.StatusOK,
			wantSub:    `"name":"checkout"`,
		},
		{
			name:       "api service get by name routes path parameter",
			method:     http.MethodGet,
			path:       "/api/v1/services/checkout",
			teamHeader: "platform",
			wantStatus: http.StatusOK,
			wantSub:    `"name":"checkout"`,
		},
		{
			name:       "api create deployment routes path parameter",
			method:     http.MethodPost,
			path:       "/api/v1/services/checkout/deployments",
			teamHeader: "platform",
			body:       `{"version":"v1.0.0","deployed_by":"tester"}`,
			wantStatus: http.StatusCreated,
			wantSub:    `"version":"v1.0.0"`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			if tc.teamHeader != "" {
				req.Header.Set("X-Team", tc.teamHeader)
			}
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tc.wantSub) {
				t.Fatalf("body = %q, want substring %q", rec.Body.String(), tc.wantSub)
			}
		})
	}
}
