package grpcserver

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	pb "github.com/joshydavid/mini-forge/backend/gen/miniforge/v1"
	"github.com/joshydavid/mini-forge/backend/internal/store"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type mockServiceStore struct {
	services     []store.Service
	byName       map[string]store.Service
	listErr      error
	getByNameErr error
	createErr    error
}

func (m *mockServiceStore) List(_ context.Context) ([]store.Service, error) {
	if m.listErr != nil {
		return nil, m.listErr
	}
	return m.services, nil
}

func (m *mockServiceStore) GetByName(_ context.Context, name string) (store.Service, error) {
	if m.getByNameErr != nil {
		return store.Service{}, m.getByNameErr
	}
	svc, ok := m.byName[name]
	if !ok {
		return store.Service{}, pgx.ErrNoRows
	}
	return svc, nil
}

func (m *mockServiceStore) Create(_ context.Context, name, repoURL, ownerTeam string) (store.Service, error) {
	if m.createErr != nil {
		return store.Service{}, m.createErr
	}
	return store.Service{
		ID:        10,
		Name:      name,
		RepoURL:   repoURL,
		OwnerTeam: ownerTeam,
		CreatedAt: time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, 12, 6, 3, 5, 0, 0, time.UTC),
	}, nil
}

func TestListServices(t *testing.T) {
	now := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		services  []store.Service
		listErr   error
		wantCode  codes.Code
		wantCount int
	}{
		{
			name: "returns mapped services",
			services: []store.Service{
				{ID: 1, Name: "checkout", RepoURL: "https://example.com/c", OwnerTeam: "Platform", CreatedAt: now, UpdatedAt: now},
				{ID: 2, Name: "apple-tv", RepoURL: "https://example.com/a", OwnerTeam: "Apple TV", CreatedAt: now, UpdatedAt: now},
			},
			wantCode:  codes.OK,
			wantCount: 2,
		},
		{
			name:      "returns empty slice when no services",
			services:  []store.Service{},
			wantCode:  codes.OK,
			wantCount: 0,
		},
		{
			name:     "store error returns Internal",
			listErr:  errors.New("db failure"),
			wantCode: codes.Internal,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := &Server{
				Store: &mockServiceStore{
					services: tc.services,
					listErr:  tc.listErr,
				},
			}

			resp, err := srv.ListServices(context.Background(), &pb.ListServicesRequest{})
			if status.Code(err) != tc.wantCode {
				t.Fatalf("status code = %v, want %v (err: %v)", status.Code(err), tc.wantCode, err)
			}
			if tc.wantCode != codes.OK {
				return
			}
			if len(resp.Services) != tc.wantCount {
				t.Fatalf("len(Services) = %d, want %d", len(resp.Services), tc.wantCount)
			}
			if tc.wantCount > 0 {
				if resp.Services[0].Name != "checkout" || resp.Services[0].CreatedAt != now.Format(time.RFC3339) {
					t.Fatalf("unexpected first proto service: %+v", resp.Services[0])
				}
			}
		})
	}
}

func TestGetService(t *testing.T) {
	now := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		reqName  string
		storeErr error
		wantCode codes.Code
	}{
		{
			name:     "existing service returns OK",
			reqName:  "checkout",
			wantCode: codes.OK,
		},
		{
			name:     "missing service returns NotFound",
			reqName:  "missing",
			wantCode: codes.NotFound,
		},
		{
			name:     "store error returns Internal",
			reqName:  "checkout",
			storeErr: errors.New("connection lost"),
			wantCode: codes.Internal,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := &Server{
				Store: &mockServiceStore{
					byName: map[string]store.Service{
						"checkout": {ID: 1, Name: "checkout", OwnerTeam: "Platform", CreatedAt: now, UpdatedAt: now},
					},
					getByNameErr: tc.storeErr,
				},
			}

			got, err := srv.GetService(context.Background(), &pb.GetServiceRequest{Name: tc.reqName})
			if status.Code(err) != tc.wantCode {
				t.Fatalf("status code = %v, want %v (err: %v)", status.Code(err), tc.wantCode, err)
			}
			if tc.wantCode == codes.OK && got.Name != tc.reqName {
				t.Fatalf("Name = %q, want %q", got.Name, tc.reqName)
			}
		})
	}
}

func TestCreateService(t *testing.T) {
	tests := []struct {
		name      string
		req       *pb.CreateServiceRequest
		createErr error
		wantCode  codes.Code
	}{
		{
			name:     "missing name returns InvalidArgument",
			req:      &pb.CreateServiceRequest{RepoUrl: "https://example.com", OwnerTeam: "Platform"},
			wantCode: codes.InvalidArgument,
		},
		{
			name:     "valid request creates service",
			req:      &pb.CreateServiceRequest{Name: "checkout", RepoUrl: "https://example.com", OwnerTeam: "Platform"},
			wantCode: codes.OK,
		},
		{
			name:      "store error returns Internal",
			req:       &pb.CreateServiceRequest{Name: "checkout"},
			createErr: errors.New("insert error"),
			wantCode:  codes.Internal,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := &Server{
				Store: &mockServiceStore{createErr: tc.createErr},
			}

			got, err := srv.CreateService(context.Background(), tc.req)
			if status.Code(err) != tc.wantCode {
				t.Fatalf("status code = %v, want %v (err: %v)", status.Code(err), tc.wantCode, err)
			}
			if tc.wantCode == codes.OK {
				if got.Id != 10 || got.Name != tc.req.Name || got.OwnerTeam != tc.req.OwnerTeam {
					t.Fatalf("unexpected proto response: %+v", got)
				}
			}
		})
	}
}
