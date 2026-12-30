package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/joshydavid/mini-forge/backend/internal/deployer"
	"github.com/joshydavid/mini-forge/backend/internal/store"
)

type mockStore struct {
	mu sync.Mutex

	services      []store.Service
	byName        map[string]store.Service
	latestBySvcID map[int]store.Deployment
	deployments   map[int][]store.Deployment
	byIdempKey    map[string]store.Deployment

	createErr           error
	listErr             error
	getByNameErr        error
	createDeploymentErr error
	listDeploymentsErr  error
	updateStatusErr     error

	nextDepID           int
	listCalls           int
	createDepKeys       []string
	statusUpdates       map[int]string
	statusUpdatedSignal chan struct{}
}

func newMockStore() *mockStore {
	return &mockStore{
		byName:              make(map[string]store.Service),
		latestBySvcID:       make(map[int]store.Deployment),
		deployments:         make(map[int][]store.Deployment),
		byIdempKey:          make(map[string]store.Deployment),
		statusUpdates:       make(map[int]string),
		nextDepID:           1,
		statusUpdatedSignal: make(chan struct{}, 4),
	}
}

func (m *mockStore) Create(_ context.Context, name, repoURL, ownerTeam string) (store.Service, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.createErr != nil {
		return store.Service{}, m.createErr
	}
	svc := store.Service{
		ID:        len(m.services) + 1,
		Name:      name,
		RepoURL:   repoURL,
		OwnerTeam: ownerTeam,
		CreatedAt: time.Unix(1000, 0).UTC(),
		UpdatedAt: time.Unix(1000, 0).UTC(),
	}
	m.services = append(m.services, svc)
	m.byName[name] = svc
	return svc, nil
}

func (m *mockStore) List(_ context.Context) ([]store.Service, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.listCalls++
	if m.listErr != nil {
		return nil, m.listErr
	}
	out := make([]store.Service, len(m.services))
	copy(out, m.services)
	return out, nil
}

func (m *mockStore) LatestDeployment(_ context.Context, serviceID int) (store.Deployment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	dep, ok := m.latestBySvcID[serviceID]
	if !ok {
		return store.Deployment{}, pgx.ErrNoRows
	}
	return dep, nil
}

func (m *mockStore) GetByName(_ context.Context, name string) (store.Service, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.getByNameErr != nil {
		return store.Service{}, m.getByNameErr
	}
	svc, ok := m.byName[name]
	if !ok {
		return store.Service{}, pgx.ErrNoRows
	}
	return svc, nil
}

func (m *mockStore) CreateDeployment(_ context.Context, serviceID int, version, deployedBy, idempotencyKey, initialStatus string) (store.Deployment, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.createDepKeys = append(m.createDepKeys, idempotencyKey)
	if m.createDeploymentErr != nil {
		return store.Deployment{}, false, m.createDeploymentErr
	}
	if idempotencyKey != "" {
		if existing, ok := m.byIdempKey[idempotencyKey]; ok {
			return existing, false, nil
		}
	}
	dep := store.Deployment{
		ID:         m.nextDepID,
		ServiceID:  serviceID,
		Version:    version,
		Status:     initialStatus,
		DeployedBy: deployedBy,
		DeployedAt: time.Unix(2000, 0).UTC(),
	}
	m.statusUpdates[dep.ID] = initialStatus
	m.nextDepID++
	if idempotencyKey != "" {
		m.byIdempKey[idempotencyKey] = dep
	}
	m.deployments[serviceID] = append([]store.Deployment{dep}, m.deployments[serviceID]...)
	m.latestBySvcID[serviceID] = dep
	return dep, true, nil
}

func (m *mockStore) ListDeployments(_ context.Context, serviceID int) ([]store.Deployment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.listDeploymentsErr != nil {
		return nil, m.listDeploymentsErr
	}
	deps := m.deployments[serviceID]
	out := make([]store.Deployment, len(deps))
	copy(out, deps)
	return out, nil
}

func (m *mockStore) UpdateDeploymentStatus(_ context.Context, id int, status string) error {
	m.mu.Lock()
	if m.updateStatusErr != nil {
		m.mu.Unlock()
		return m.updateStatusErr
	}
	m.statusUpdates[id] = status
	for key, d := range m.byIdempKey {
		if d.ID == id {
			d.Status = status
			m.byIdempKey[key] = d
		}
	}
	m.mu.Unlock()
	select {
	case m.statusUpdatedSignal <- struct{}{}:
	default:
	}
	return nil
}

type mockCache struct {
	mu        sync.Mutex
	data      map[string]string
	getErr    error
	delCalls  []string
	setCalls  []string
	delSignal chan struct{}
}

func newMockCache() *mockCache {
	return &mockCache{
		data:      make(map[string]string),
		delSignal: make(chan struct{}, 8),
	}
}

func (m *mockCache) Get(_ context.Context, key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.getErr != nil {
		return "", m.getErr
	}
	v, ok := m.data[key]
	if !ok {
		return "", errors.New("cache miss")
	}
	return v, nil
}

func (m *mockCache) Set(_ context.Context, key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.setCalls = append(m.setCalls, key)
	m.data[key] = value
	return nil
}

func (m *mockCache) Del(_ context.Context, key string) error {
	m.mu.Lock()
	m.delCalls = append(m.delCalls, key)
	delete(m.data, key)
	m.mu.Unlock()
	select {
	case m.delSignal <- struct{}{}:
	default:
	}
	return nil
}

type deployCall struct {
	team    string
	name    string
	version string
}

type mockDeployer struct {
	mu    sync.Mutex
	err   error
	calls []deployCall
}

func (m *mockDeployer) Deploy(_ context.Context, team, name, version string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, deployCall{team: team, name: name, version: version})
	return m.err
}

func TestServicesHandlerList(t *testing.T) {
	errDB := errors.New("postgres down")

	tests := []struct {
		name          string
		cachedPayload string
		services      []store.Service
		latest        map[int]store.Deployment
		listErr       error
		wantStatus    int
		wantStoreHits int
		wantCached    bool
		wantCount     int
		wantLatestVer string
		wantLatestSt  string
	}{
		{
			name:          "cache hit skips store",
			cachedPayload: `[{"id":1,"name":"cached-svc","repo_url":"","owner_team":"platform","created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"}]`,
			wantStatus:    http.StatusOK,
			wantStoreHits: 0,
			wantCached:    true,
			wantCount:     1,
		},
		{
			name: "cache miss folds latest deployment and populates cache",
			services: []store.Service{
				{ID: 1, Name: "checkout", OwnerTeam: "Platform"},
			},
			latest: map[int]store.Deployment{
				1: {ID: 10, ServiceID: 1, Version: "v1.4.0", Status: "healthy"},
			},
			wantStatus:    http.StatusOK,
			wantStoreHits: 1,
			wantCached:    true,
			wantCount:     1,
			wantLatestVer: "v1.4.0",
			wantLatestSt:  "healthy",
		},
		{
			name: "cache miss with never-deployed service omits deployment fields",
			services: []store.Service{
				{ID: 2, Name: "apple-tv", OwnerTeam: "Apple TV"},
			},
			wantStatus:    http.StatusOK,
			wantStoreHits: 1,
			wantCached:    true,
			wantCount:     1,
		},
		{
			name:          "store error returns 500 without caching",
			listErr:       errDB,
			wantStatus:    http.StatusInternalServerError,
			wantStoreHits: 1,
			wantCached:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st := newMockStore()
			st.services = tc.services
			for k, v := range tc.latest {
				st.latestBySvcID[k] = v
			}
			st.listErr = tc.listErr

			c := newMockCache()
			if tc.cachedPayload != "" {
				c.data[servicesListKey] = tc.cachedPayload
			}

			h := &ServicesHandler{Store: st, Cache: c}
			req := httptest.NewRequest(http.MethodGet, "/api/v1/services", nil)
			rec := httptest.NewRecorder()

			h.List(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if st.listCalls != tc.wantStoreHits {
				t.Fatalf("Store.List calls = %d, want %d", st.listCalls, tc.wantStoreHits)
			}
			_, hasCache := c.data[servicesListKey]
			if hasCache != tc.wantCached {
				t.Fatalf("cache populated = %v, want %v", hasCache, tc.wantCached)
			}
			if tc.wantStatus != http.StatusOK {
				return
			}

			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Fatalf("Content-Type = %q, want application/json", ct)
			}
			var got []serviceResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("unmarshal response: %v", err)
			}
			if len(got) != tc.wantCount {
				t.Fatalf("len(services) = %d, want %d", len(got), tc.wantCount)
			}
			if tc.wantCount > 0 {
				if got[0].LatestVersion != tc.wantLatestVer || got[0].LatestStatus != tc.wantLatestSt {
					t.Fatalf("latest = (%q, %q), want (%q, %q)", got[0].LatestVersion, got[0].LatestStatus, tc.wantLatestVer, tc.wantLatestSt)
				}
			}
		})
	}
}

func TestServicesHandlerCreateValidation(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		createErr  error
		wantStatus int
		wantDel    bool
	}{
		{
			name:       "valid service invalidates cache",
			body:       `{"name":"checkout","repo_url":"https://example.com/repo","owner_team":"Platform"}`,
			wantStatus: http.StatusCreated,
			wantDel:    true,
		},
		{
			name:       "invalid json returns 400",
			body:       `{bad`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "missing name returns 400",
			body:       `{"repo_url":"https://example.com/repo","owner_team":"Platform"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "store failure returns 500 without cache invalidation",
			body:       `{"name":"checkout"}`,
			createErr:  errors.New("insert failed"),
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st := newMockStore()
			st.createErr = tc.createErr
			c := newMockCache()
			c.data[servicesListKey] = "cached"

			h := &ServicesHandler{Store: st, Cache: c}
			req := httptest.NewRequest(http.MethodPost, "/api/v1/services", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()

			h.Create(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if tc.wantDel && len(c.delCalls) == 0 {
				t.Fatalf("expected cache invalidation on create")
			}
			if !tc.wantDel && len(c.delCalls) != 0 {
				t.Fatalf("unexpected cache invalidation: %v", c.delCalls)
			}
		})
	}
}

func TestDeploymentsHandlerCreateAndIdempotency(t *testing.T) {
	svc := store.Service{
		ID:        7,
		Name:      "checkout",
		OwnerTeam: "Apple TV",
	}

	tests := []struct {
		name             string
		serviceName      string
		body             string
		idempotencyKey   string
		existingIdempDep *store.Deployment
		getByNameErr     error
		createDepErr     error
		deployErr        error
		wantStatus       int
		wantErrBody      string
		wantDeployCalls  int
		wantFinalStatus  string
		wantDepID        int
		wantDelCountMin  int
	}{
		{
			name:        "unknown service returns 404",
			serviceName: "missing",
			body:        `{"version":"v1.0.0","deployed_by":"alice"}`,
			wantStatus:  http.StatusNotFound,
			wantErrBody: "service not found",
		},
		{
			name:         "get service store error returns 500",
			serviceName:  "checkout",
			body:         `{"version":"v1.0.0","deployed_by":"alice"}`,
			getByNameErr: errors.New("db error"),
			wantStatus:   http.StatusInternalServerError,
			wantErrBody:  "could not get service",
		},
		{
			name:        "malformed json returns 400",
			serviceName: "checkout",
			body:        `{not-json`,
			wantStatus:  http.StatusBadRequest,
			wantErrBody: "invalid request body",
		},
		{
			name:        "missing version returns 400",
			serviceName: "checkout",
			body:        `{"deployed_by":"alice"}`,
			wantStatus:  http.StatusBadRequest,
			wantErrBody: "version and deployed_by are required",
		},
		{
			name:        "missing deployed_by returns 400",
			serviceName: "checkout",
			body:        `{"version":"v1.0.0"}`,
			wantStatus:  http.StatusBadRequest,
			wantErrBody: "version and deployed_by are required",
		},
		{
			name:        "both version and deployed_by empty returns 400",
			serviceName: "checkout",
			body:        `{"version":"","deployed_by":""}`,
			wantStatus:  http.StatusBadRequest,
			wantErrBody: "version and deployed_by are required",
		},
		{
			name:         "create deployment error returns 500",
			serviceName:  "checkout",
			body:         `{"version":"v1.0.0","deployed_by":"alice"}`,
			createDepErr: errors.New("insert error"),
			wantStatus:   http.StatusInternalServerError,
			wantErrBody:  "could not create deployment",
		},
		{
			name:            "fresh deployment without idempotency key runs deploy and marks healthy",
			serviceName:     "checkout",
			body:            `{"version":"v1.2.0","deployed_by":"alice"}`,
			wantStatus:      http.StatusCreated,
			wantDeployCalls: 1,
			wantFinalStatus: "healthy",
			wantDepID:       1,
			wantDelCountMin: 2,
		},
		{
			name:            "fresh deployment failure marks status failed",
			serviceName:     "checkout",
			body:            `{"version":"v1.2.1","deployed_by":"alice"}`,
			idempotencyKey:  "req-fail-1",
			deployErr:       errors.New("canary failed"),
			wantStatus:      http.StatusCreated,
			wantDeployCalls: 1,
			wantFinalStatus: "failed",
			wantDepID:       1,
			wantDelCountMin: 2,
		},
		{
			name:            "stable failure with verified rollback",
			serviceName:     "checkout",
			body:            `{"version":"v1.2.1","deployed_by":"alice"}`,
			deployErr:       errors.Join(errors.New("stable failed"), deployer.ErrRolledBack),
			wantStatus:      http.StatusCreated,
			wantDeployCalls: 1,
			wantFinalStatus: "rolled_back",
			wantDepID:       1,
			wantDelCountMin: 2,
		},
		{
			name:            "stable failure and unsuccessful rollback",
			serviceName:     "checkout",
			body:            `{"version":"v1.2.1","deployed_by":"alice"}`,
			deployErr:       errors.Join(errors.New("stable failed"), deployer.ErrRollbackFailed),
			wantStatus:      http.StatusCreated,
			wantDeployCalls: 1,
			wantFinalStatus: "rollback_failed",
			wantDepID:       1,
			wantDelCountMin: 2,
		},
		{
			name:           "retry with idempotency key returns original healthy deployment without redeploy",
			serviceName:    "checkout",
			body:           `{"version":"v1.2.0","deployed_by":"alice"}`,
			idempotencyKey: "req-abc-123",
			existingIdempDep: &store.Deployment{
				ID:         42,
				ServiceID:  7,
				Version:    "v1.2.0",
				Status:     "healthy",
				DeployedBy: "alice",
			},
			wantStatus:      http.StatusCreated,
			wantDeployCalls: 0,
			wantDepID:       42,
			wantDelCountMin: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st := newMockStore()
			st.byName[svc.Name] = svc
			st.getByNameErr = tc.getByNameErr
			st.createDeploymentErr = tc.createDepErr
			if tc.existingIdempDep != nil {
				st.byIdempKey[tc.idempotencyKey] = *tc.existingIdempDep
			}

			c := newMockCache()
			c.data[servicesListKey] = "stale"
			dep := &mockDeployer{err: tc.deployErr}

			h := &DeploymentsHandler{
				Store:    st,
				Cache:    c,
				Deployer: dep,
			}

			req := httptest.NewRequest(http.MethodPost, "/api/v1/services/"+tc.serviceName+"/deployments", strings.NewReader(tc.body))
			req.SetPathValue("name", tc.serviceName)
			if tc.idempotencyKey != "" {
				req.Header.Set("Idempotency-Key", tc.idempotencyKey)
			}
			rec := httptest.NewRecorder()

			h.Create(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if tc.wantErrBody != "" {
				if !strings.Contains(rec.Body.String(), tc.wantErrBody) {
					t.Fatalf("body = %q, want substring %q", rec.Body.String(), tc.wantErrBody)
				}
				return
			}

			var got store.Deployment
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("unmarshal response: %v", err)
			}
			if got.ID != tc.wantDepID {
				t.Fatalf("deployment ID = %d, want %d", got.ID, tc.wantDepID)
			}

			if len(st.createDepKeys) != 1 || st.createDepKeys[0] != tc.idempotencyKey {
				t.Fatalf("CreateDeployment idempotency keys = %v, want [%q]", st.createDepKeys, tc.idempotencyKey)
			}

			if tc.wantDeployCalls > 0 {
				select {
				case <-st.statusUpdatedSignal:
				case <-time.After(500 * time.Millisecond):
					t.Fatalf("timed out waiting for background deploy status update")
				}

				deadline := time.After(500 * time.Millisecond)
				for {
					c.mu.Lock()
					gotDelCount := len(c.delCalls)
					c.mu.Unlock()
					if gotDelCount >= tc.wantDelCountMin {
						break
					}
					select {
					case <-c.delSignal:
					case <-deadline:
						t.Fatalf("timed out waiting for Cache.Del calls: got %d, want >= %d", gotDelCount, tc.wantDelCountMin)
					}
				}

				st.mu.Lock()
				gotFinal := st.statusUpdates[got.ID]
				st.mu.Unlock()
				if gotFinal != tc.wantFinalStatus {
					t.Fatalf("final status = %q, want %q", gotFinal, tc.wantFinalStatus)
				}
			}

			dep.mu.Lock()
			gotDeployCalls := len(dep.calls)
			dep.mu.Unlock()
			if gotDeployCalls != tc.wantDeployCalls {
				t.Fatalf("Deploy() calls = %d, want %d", gotDeployCalls, tc.wantDeployCalls)
			}

			c.mu.Lock()
			gotDelCount := len(c.delCalls)
			c.mu.Unlock()
			if gotDelCount < tc.wantDelCountMin {
				t.Fatalf("Cache.Del calls = %d, want >= %d", gotDelCount, tc.wantDelCountMin)
			}
		})
	}
}

func TestDeploymentsHandlerIdempotencyReplay(t *testing.T) {
	tests := []struct {
		name string
		key1 string
		key2 string

		wantSameID      bool
		wantDeployCalls int
	}{
		{
			name: "same idempotency key returns original deployment without redeploy",
			key1: "idem-1",
			key2: "idem-1",

			wantSameID:      true,
			wantDeployCalls: 1,
		},
		{
			name: "different idempotency keys create separate deployments",
			key1: "idem-1",
			key2: "idem-2",

			wantSameID:      false,
			wantDeployCalls: 2,
		},
		{
			name: "empty idempotency keys create separate deployments",
			key1: "",
			key2: "",

			wantSameID:      false,
			wantDeployCalls: 2,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := store.Service{ID: 7, Name: "checkout", OwnerTeam: "Platform"}
			st := newMockStore()
			st.byName[svc.Name] = svc
			c := newMockCache()
			dep := &mockDeployer{}
			h := &DeploymentsHandler{Store: st, Cache: c, Deployer: dep}

			send := func(key string) store.Deployment {
				req := httptest.NewRequest(http.MethodPost, "/api/v1/services/checkout/deployments", strings.NewReader(`{"version":"v1.0.0","deployed_by":"bob"}`))
				req.SetPathValue("name", "checkout")
				if key != "" {
					req.Header.Set("Idempotency-Key", key)
				}
				rec := httptest.NewRecorder()
				h.Create(rec, req)
				// 201 = running now, 202 = queued behind another deploy.
				if rec.Code != http.StatusCreated && rec.Code != http.StatusAccepted {
					t.Fatalf("status = %d, want 201 or 202 (body: %s)", rec.Code, rec.Body.String())
				}
				var out store.Deployment
				if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
					t.Fatalf("unmarshal response: %v", err)
				}
				return out
			}

			// Wait until a deployment reaches a final status, not just
			// the first status update (which is "deploying").
			waitForFinalStatus := func(id int, want string) {
				deadline := time.Now().Add(2 * time.Second)
				for {
					st.mu.Lock()
					got := st.statusUpdates[id]
					st.mu.Unlock()
					if got == want {
						return
					}
					if time.Now().After(deadline) {
						t.Fatalf("timed out waiting for deployment %d to reach %q, got %q", id, want, got)
					}
					time.Sleep(10 * time.Millisecond)
				}
			}

			// Wait until Deploy() has been called n times.
			waitForDeployCalls := func(n int) {
				deadline := time.Now().Add(2 * time.Second)
				for {
					dep.mu.Lock()
					calls := len(dep.calls)
					dep.mu.Unlock()
					if calls == n {
						return
					}
					if time.Now().After(deadline) {
						t.Fatalf("timed out waiting for Deploy() calls: got %d, want %d", calls, n)
					}
					time.Sleep(10 * time.Millisecond)
				}
			}

			d1 := send(tc.key1)
			waitForDeployCalls(1)
			waitForFinalStatus(d1.ID, "healthy")

			d2 := send(tc.key2)
			if tc.wantDeployCalls == 2 {
				waitForDeployCalls(2)
				waitForFinalStatus(d2.ID, "healthy")
			}

			if tc.wantSameID && d1.ID != d2.ID {
				t.Fatalf("expected same deployment ID, got %d vs %d", d1.ID, d2.ID)
			}
			if !tc.wantSameID && d1.ID == d2.ID {
				t.Fatalf("expected distinct deployment IDs, both got %d", d1.ID)
			}

			dep.mu.Lock()
			calls := len(dep.calls)
			dep.mu.Unlock()
			if calls != tc.wantDeployCalls {
				t.Fatalf("Deploy() called %d times, want %d", calls, tc.wantDeployCalls)
			}
		})
	}
}

func TestServicesHandlerGetByName(t *testing.T) {
	tests := []struct {
		name        string
		serviceName string
		storeErr    error
		wantStatus  int
	}{
		{
			name:        "existing service returns 200",
			serviceName: "checkout",
			wantStatus:  http.StatusOK,
		},
		{
			name:        "missing service returns 404",
			serviceName: "unknown",
			wantStatus:  http.StatusNotFound,
		},
		{
			name:        "store error returns 500",
			serviceName: "checkout",
			storeErr:    errors.New("db error"),
			wantStatus:  http.StatusInternalServerError,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st := newMockStore()
			st.byName["checkout"] = store.Service{ID: 1, Name: "checkout", OwnerTeam: "Platform"}
			st.getByNameErr = tc.storeErr
			h := &ServicesHandler{Store: st, Cache: newMockCache()}

			req := httptest.NewRequest(http.MethodGet, "/api/v1/services/"+tc.serviceName, nil)
			req.SetPathValue("name", tc.serviceName)
			rec := httptest.NewRecorder()
			h.GetByName(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
		})
	}
}

func TestDeploymentsHandlerList(t *testing.T) {
	tests := []struct {
		name         string
		serviceName  string
		getByNameErr error
		listDepsErr  error
		wantStatus   int
		wantCount    int
	}{
		{
			name:        "lists deployments for existing service",
			serviceName: "checkout",
			wantStatus:  http.StatusOK,
			wantCount:   1,
		},
		{
			name:        "missing service returns 404",
			serviceName: "unknown",
			wantStatus:  http.StatusNotFound,
		},
		{
			name:         "get service error returns 500",
			serviceName:  "checkout",
			getByNameErr: errors.New("db error"),
			wantStatus:   http.StatusInternalServerError,
		},
		{
			name:        "list deployments error returns 500",
			serviceName: "checkout",
			listDepsErr: errors.New("query error"),
			wantStatus:  http.StatusInternalServerError,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st := newMockStore()
			st.byName["checkout"] = store.Service{ID: 7, Name: "checkout", OwnerTeam: "Platform"}
			st.deployments[7] = []store.Deployment{{ID: 1, ServiceID: 7, Version: "v1.0.0", Status: "healthy"}}
			st.getByNameErr = tc.getByNameErr
			st.listDeploymentsErr = tc.listDepsErr

			h := &DeploymentsHandler{Store: st, Cache: newMockCache(), Deployer: &mockDeployer{}}
			req := httptest.NewRequest(http.MethodGet, "/api/v1/services/"+tc.serviceName+"/deployments", nil)
			req.SetPathValue("name", tc.serviceName)
			rec := httptest.NewRecorder()
			h.List(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if tc.wantStatus == http.StatusOK {
				var deps []store.Deployment
				if err := json.Unmarshal(rec.Body.Bytes(), &deps); err != nil {
					t.Fatalf("unmarshal: %v", err)
				}
				if len(deps) != tc.wantCount {
					t.Fatalf("len(deps) = %d, want %d", len(deps), tc.wantCount)
				}
			}
		})
	}
}

type blockingDeployer struct {
	release chan struct{}
	started []string
}

func (d *blockingDeployer) Deploy(_ context.Context, _, _, version string) error {
	d.started = append(d.started, version)
	if version == "v1.0.0" {
		<-d.release
		return errors.New("first rollout failed")
	}
	return nil
}

func TestDeploymentScheduling(t *testing.T) {
	for _, tc := range []struct {
		name, second string
		code         int
		wantStarted  int
	}{
		{"same service waits for failed rollout", "checkout", http.StatusAccepted, 1},
		{"different service can finish independently", "payments", http.StatusCreated, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				st := newMockStore()
				st.byName["checkout"] = store.Service{ID: 1, Name: "checkout"}
				st.byName["payments"] = store.Service{ID: 2, Name: "payments"}
				d := &blockingDeployer{release: make(chan struct{})}
				h := &DeploymentsHandler{Store: st, Cache: newMockCache(), Deployer: d}
				send := func(name, version string, code int) {
					req := httptest.NewRequest("POST", "/", strings.NewReader(`{"version":"`+version+`","deployed_by":"bob"}`))
					req.SetPathValue("name", name)
					w := httptest.NewRecorder()
					h.Create(w, req)
					if w.Code != code {
						t.Errorf("response %d, want %d: %s", w.Code, code, w.Body.String())
					}
					synctest.Wait()
				}
				send("checkout", "v1.0.0", 201)
				send(tc.second, "v1.0.1", tc.code)
				if len(d.started) != tc.wantStarted {
					t.Errorf("started before release: %v", d.started)
				}
				if tc.code == 202 && st.statusUpdates[2] != "queued" {
					t.Errorf("second status: %s", st.statusUpdates[2])
				}
				close(d.release)
				synctest.Wait()
				if strings.Join(d.started, ",") != "v1.0.0,v1.0.1" || st.statusUpdates[1] != "failed" || st.statusUpdates[2] != "healthy" {
					t.Errorf("started %v, states %v", d.started, st.statusUpdates)
				}
			})
		})
	}
}

func TestDeploymentQueueRetries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMockStore()
		st.byName["checkout"] = store.Service{ID: 1, Name: "checkout"}
		st.byName["billing"] = store.Service{ID: 2, Name: "billing"}
		d := &blockingDeployer{release: make(chan struct{})}
		cache := newMockCache()
		h := &DeploymentsHandler{Store: st, Cache: cache, Deployer: d}
		send := func(service, key, version, actor string) *httptest.ResponseRecorder {
			req := httptest.NewRequest("POST", "/", strings.NewReader(`{"version":"`+version+`","deployed_by":"`+actor+`"}`))
			req.SetPathValue("name", service)
			req.Header.Set("Idempotency-Key", key)
			w := httptest.NewRecorder()
			h.Create(w, req)
			return w
		}
		check := func(w *httptest.ResponseRecorder, code, id int, status, replayed string) {
			t.Helper()
			if w.Code != code || w.Header().Get("Idempotency-Replayed") != replayed {
				t.Errorf("got %d headers=%v body=%s, want %d replayed=%q", w.Code, w.Header(), w.Body, code, replayed)
			}
			if id != 0 {
				var dep store.Deployment
				if err := json.Unmarshal(w.Body.Bytes(), &dep); err != nil || dep.ID != id || dep.Status != status {
					t.Errorf("got %s, want id=%d status=%s", w.Body, id, status)
				}
			}
		}
		// Concurrent first requests must elect exactly one worker, even
		// before the first rollout has had a chance to change the row.
		replies := make(chan *httptest.ResponseRecorder, 8)
		for range cap(replies) {
			go func() { replies <- send("checkout", "a", "v1.0.0", "bob") }()
		}
		fresh := 0
		for range cap(replies) {
			w := <-replies
			if w.Header().Get("Idempotency-Replayed") == "" {
				fresh++
				check(w, 201, 1, "deploying", "")
			} else {
				check(w, 201, 1, "deploying", "true")
			}
		}
		if fresh != 1 {
			t.Errorf("got %d fresh requests, want one", fresh)
		}
		synctest.Wait()
		for _, tc := range []struct{ service, version, actor string }{
			{"billing", "v1.0.0", "bob"}, {"checkout", "v2.0.0", "bob"}, {"checkout", "v1.0.0", "alice"},
		} {
			check(send(tc.service, "a", tc.version, tc.actor), 409, 0, "", "")
		}
		check(send("checkout", "a", "v1.0.0", "bob"), 201, 1, "deploying", "true")
		st.createDeploymentErr = errors.New("write failed")
		check(send("checkout", "b", "v1.0.1", "bob"), 500, 0, "", "")
		st.createDeploymentErr = nil
		check(send("checkout", "b", "v1.0.1", "bob"), 202, 2, "queued", "")
		check(send("checkout", "b", "v1.0.1", "bob"), 202, 2, "queued", "true")
		check(send("checkout", "c", "v1.0.2", "bob"), 202, 3, "queued", "")
		synctest.Wait()
		if len(d.started) != 1 || len(cache.delCalls) != 3 {
			t.Errorf("unexpected work before release: started=%v invalidations=%v", d.started, cache.delCalls)
		}
		close(d.release)
		synctest.Wait()
		check(send("checkout", "a", "v1.0.0", "bob"), 201, 1, "failed", "true")
		check(send("checkout", "b", "v1.0.1", "bob"), 201, 2, "healthy", "true")
		check(send("checkout", "d", "v1.0.3", "bob"), 201, 4, "deploying", "")
		synctest.Wait()
		if got := strings.Join(d.started, ","); got != "v1.0.0,v1.0.1,v1.0.2,v1.0.3" {
			t.Errorf("unexpected rollout order: %s", got)
		}
	})
}
