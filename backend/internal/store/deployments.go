package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Deployment is one row in the deployments table.
type Deployment struct {
	ID         int       `json:"id"`
	ServiceID  int       `json:"service_id"`
	Version    string    `json:"version"`
	Status     string    `json:"status"`
	DeployedBy string    `json:"deployed_by"`
	DeployedAt time.Time `json:"deployed_at"`
}

// CreateDeployment returns the deployment and whether this call inserted it.
// If idempotencyKey was already used, it returns the original deployment
// instead of creating a duplicate. An empty key means no dedup: every call
// creates a new row.
func (s *Store) CreateDeployment(ctx context.Context, serviceID int, version, deployedBy, idempotencyKey, initialStatus string) (Deployment, bool, error) {
	var key any = idempotencyKey
	if idempotencyKey == "" {
		key = nil
	}
	var d Deployment
	err := s.pool.QueryRow(ctx,
		`INSERT INTO deployments (service_id, version, status, deployed_by, idempotency_key)
		 VALUES ($1, $2, $5, $3, $4)
		 ON CONFLICT (idempotency_key) DO NOTHING
		 RETURNING id, service_id, version, status, deployed_by, deployed_at`,
		serviceID, version, deployedBy, key, initialStatus,
	).Scan(&d.ID, &d.ServiceID, &d.Version, &d.Status, &d.DeployedBy, &d.DeployedAt)
	if err == nil {
		return d, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return d, false, err
	}
	// The key already exists: return the original deployment.
	d, err = s.GetDeploymentByKey(ctx, idempotencyKey)
	return d, false, err
}

// GetDeploymentByKey returns the deployment recorded under an idempotency key.
func (s *Store) GetDeploymentByKey(ctx context.Context, key string) (Deployment, error) {
	var d Deployment
	err := s.pool.QueryRow(ctx,
		`SELECT id, service_id, version, status, deployed_by, deployed_at
		 FROM deployments WHERE idempotency_key = $1`,
		key,
	).Scan(&d.ID, &d.ServiceID, &d.Version, &d.Status, &d.DeployedBy, &d.DeployedAt)
	return d, err
}

// ListDeployments returns a service's deployments, newest first.
func (s *Store) ListDeployments(ctx context.Context, serviceID int) ([]Deployment, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, service_id, version, status, deployed_by, deployed_at
		 FROM deployments WHERE service_id = $1 ORDER BY id DESC`,
		serviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	deployments := []Deployment{}
	for rows.Next() {
		var d Deployment
		if err := rows.Scan(&d.ID, &d.ServiceID, &d.Version, &d.Status, &d.DeployedBy, &d.DeployedAt); err != nil {
			return nil, err
		}
		deployments = append(deployments, d)
	}
	return deployments, rows.Err()
}

// LatestDeployment returns a service's newest deployment, or ErrNoRows.
func (s *Store) LatestDeployment(ctx context.Context, serviceID int) (Deployment, error) {
	var d Deployment
	err := s.pool.QueryRow(ctx,
		`SELECT id, service_id, version, status, deployed_by, deployed_at
		 FROM deployments WHERE service_id = $1 ORDER BY id DESC LIMIT 1`,
		serviceID,
	).Scan(&d.ID, &d.ServiceID, &d.Version, &d.Status, &d.DeployedBy, &d.DeployedAt)
	return d, err
}

// UpdateDeploymentStatus flips a deployment's status, e.g. deploying -> healthy.
func (s *Store) UpdateDeploymentStatus(ctx context.Context, id int, status string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE deployments SET status = $1 WHERE id = $2`,
		status, id)
	return err
}
