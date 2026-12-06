// Package store talks to PostgreSQL: services live here.
package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Service is one row in the services table.
type Service struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	RepoURL   string    `json:"repo_url"`
	OwnerTeam string    `json:"owner_team"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type dbPool interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Store wraps the connection pool.
type Store struct {
	pool dbPool
}

// New opens the pool. connString comes from DATABASE_URL.
func New(ctx context.Context, connString string) (*Store, error) {
	pool, err := pgxpool.New(ctx, connString)
	if err != nil {
		return nil, err
	}
	return &Store{pool: pool}, nil
}

// Create inserts a service and returns it with its new id.
func (s *Store) Create(ctx context.Context, name, repoURL, ownerTeam string) (Service, error) {
	var svc Service
	err := s.pool.QueryRow(ctx,
		`INSERT INTO services (name, repo_url, owner_team)
		 VALUES ($1, $2, $3)
		 RETURNING id, name, repo_url, owner_team, created_at, updated_at`,
		name, repoURL, ownerTeam,
	).Scan(&svc.ID, &svc.Name, &svc.RepoURL, &svc.OwnerTeam, &svc.CreatedAt, &svc.UpdatedAt)
	return svc, err
}

// List returns every service, ordered by name.
func (s *Store) List(ctx context.Context) ([]Service, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, name, repo_url, owner_team, created_at, updated_at
		 FROM services ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	services := []Service{}
	for rows.Next() {
		var svc Service
		if err := rows.Scan(&svc.ID, &svc.Name, &svc.RepoURL, &svc.OwnerTeam, &svc.CreatedAt, &svc.UpdatedAt); err != nil {
			return nil, err
		}
		services = append(services, svc)
	}
	return services, rows.Err()
}

// GetByName returns one service, or an error when it doesn't exist.
func (s *Store) GetByName(ctx context.Context, name string) (Service, error) {
	var svc Service
	err := s.pool.QueryRow(ctx,
		`SELECT id, name, repo_url, owner_team, created_at, updated_at
		 FROM services WHERE name = $1`, name,
	).Scan(&svc.ID, &svc.Name, &svc.RepoURL, &svc.OwnerTeam, &svc.CreatedAt, &svc.UpdatedAt)
	return svc, err
}
