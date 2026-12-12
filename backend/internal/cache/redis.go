// Package cache is the sticky note: the service list, kept in Redis for 60s.
package cache

import (
	"context"
	"time"

	"github.com/joshydavid/mini-forge/backend/internal/metrics"
	"github.com/redis/go-redis/v9"
)

const defaultTTL = 60 * time.Second

// Store is the key-value backend used by Cache.
type Store interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string, ttl time.Duration) error
	Del(ctx context.Context, key string) error
}

// Cache wraps the Redis client.
type Cache struct {
	client Store
	ttl    time.Duration
}

// New connects to Redis at addr, e.g. localhost:6379.
func New(addr string) *Cache {
	return &Cache{
		client: &redisStore{client: redis.NewClient(&redis.Options{Addr: addr})},
		ttl:    defaultTTL,
	}
}

// NewWithStore builds a Cache backed by store with the given TTL.
func NewWithStore(store Store, ttl time.Duration) *Cache {
	if ttl <= 0 {
		ttl = defaultTTL
	}
	return &Cache{
		client: store,
		ttl:    ttl,
	}
}

// Get returns the cached value for key, or an error when there's no note.
func (c *Cache) Get(ctx context.Context, key string) (string, error) {
	val, err := c.client.Get(ctx, key)
	if err != nil {
		metrics.CacheRequestsTotal.WithLabelValues("miss").Inc()
		return "", err
	}
	metrics.CacheRequestsTotal.WithLabelValues("hit").Inc()
	return val, nil
}

// Set writes key with the configured expiry.
func (c *Cache) Set(ctx context.Context, key, value string) error {
	return c.client.Set(ctx, key, value, c.ttl)
}

// Del throws the note away.
func (c *Cache) Del(ctx context.Context, key string) error {
	return c.client.Del(ctx, key)
}

type redisStore struct {
	client *redis.Client
}

func (r *redisStore) Get(ctx context.Context, key string) (string, error) {
	return r.client.Get(ctx, key).Result()
}

func (r *redisStore) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	return r.client.Set(ctx, key, value, ttl).Err()
}

func (r *redisStore) Del(ctx context.Context, key string) error {
	return r.client.Del(ctx, key).Err()
}
