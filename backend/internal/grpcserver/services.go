// Package grpcserver is the gRPC front door: it implements the generated
// ServiceService interface by calling the same store the REST handlers use.
package grpcserver

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/joshydavid/mini-forge/backend/gen/miniforge/v1"
	"github.com/joshydavid/mini-forge/backend/internal/store"
)

// ServiceStore defines the persistence operations used by Server.
type ServiceStore interface {
	List(ctx context.Context) ([]store.Service, error)
	GetByName(ctx context.Context, name string) (store.Service, error)
	Create(ctx context.Context, name, repoURL, ownerTeam string) (store.Service, error)
}

// Server implements pb.ServiceServiceServer.
type Server struct {
	pb.UnimplementedServiceServiceServer
	Store ServiceStore
}

// toProto converts a store row into the wire message.
func toProto(s store.Service) *pb.Service {
	return &pb.Service{
		Id:        int32(s.ID),
		Name:      s.Name,
		RepoUrl:   s.RepoURL,
		OwnerTeam: s.OwnerTeam,
		CreatedAt: s.CreatedAt.Format(time.RFC3339),
		UpdatedAt: s.UpdatedAt.Format(time.RFC3339),
	}
}

// ListServices returns every service.
func (s *Server) ListServices(ctx context.Context, _ *pb.ListServicesRequest) (*pb.ListServicesResponse, error) {
	services, err := s.Store.List(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, "could not list services")
	}
	out := make([]*pb.Service, 0, len(services))
	for _, svc := range services {
		out = append(out, toProto(svc))
	}
	return &pb.ListServicesResponse{Services: out}, nil
}

// GetService returns one service by name.
func (s *Server) GetService(ctx context.Context, req *pb.GetServiceRequest) (*pb.Service, error) {
	svc, err := s.Store.GetByName(ctx, req.Name)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, status.Error(codes.NotFound, "service not found")
		}
		return nil, status.Error(codes.Internal, "could not get service")
	}
	return toProto(svc), nil
}

// CreateService registers a new service.
func (s *Server) CreateService(ctx context.Context, req *pb.CreateServiceRequest) (*pb.Service, error) {
	if req.Name == "" {
		return nil, status.Error(codes.InvalidArgument, "name is required")
	}
	svc, err := s.Store.Create(ctx, req.Name, req.RepoUrl, req.OwnerTeam)
	if err != nil {
		return nil, status.Error(codes.Internal, "could not create service")
	}
	return toProto(svc), nil
}
