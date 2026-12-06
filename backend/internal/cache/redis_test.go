package cache

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

var errMiss = errors.New("cache miss")

type cacheEntry struct {
	value     string
	expiresAt time.Time
}

type mockStore struct {
	mu      sync.Mutex
	entries map[string]cacheEntry
	getErr  error
	setErr  error
	delErr  error
	lastTTL time.Duration
}

func newMockStore() *mockStore {
	return &mockStore{
		entries: make(map[string]cacheEntry),
	}
}

func (m *mockStore) Get(_ context.Context, key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.getErr != nil {
		return "", m.getErr
	}
	entry, ok := m.entries[key]
	if !ok {
		return "", errMiss
	}
	if !entry.expiresAt.IsZero() && time.Now().After(entry.expiresAt) {
		delete(m.entries, key)
		return "", errMiss
	}
	return entry.value, nil
}

func (m *mockStore) Set(_ context.Context, key, value string, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastTTL = ttl
	if m.setErr != nil {
		return m.setErr
	}
	var exp time.Time
	if ttl > 0 {
		exp = time.Now().Add(ttl)
	}
	m.entries[key] = cacheEntry{
		value:     value,
		expiresAt: exp,
	}
	return nil
}

func (m *mockStore) Del(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.delErr != nil {
		return m.delErr
	}
	delete(m.entries, key)
	return nil
}

func TestCacheAsideGetSet(t *testing.T) {
	ctx := context.Background()
	errBackend := errors.New("redis unavailable")

	tests := []struct {
		name         string
		seed         map[string]string
		setKey       string
		setVal       string
		getKey       string
		getErr       error
		setErr       error
		wantVal      string
		wantGetErr   bool
		wantSetErr   bool
		wantLoader   int
		checkCacheAs bool
	}{
		{
			name:       "cache miss on empty store",
			getKey:     "services:list",
			wantGetErr: true,
		},
		{
			name:    "set then get returns stored value",
			setKey:  "services:list",
			setVal:  `[{"name":"checkout"}]`,
			getKey:  "services:list",
			wantVal: `[{"name":"checkout"}]`,
		},
		{
			name:    "overwrite existing key updates value",
			seed:    map[string]string{"services:list": `[{"name":"old"}]`},
			setKey:  "services:list",
			setVal:  `[{"name":"new"}]`,
			getKey:  "services:list",
			wantVal: `[{"name":"new"}]`,
		},
		{
			name:       "get missing key while another key exists",
			seed:       map[string]string{"services:list": `[]`},
			getKey:     "other:key",
			wantGetErr: true,
		},
		{
			name:         "cache-aside populates on miss and hits on second read",
			getKey:       "services:list",
			wantVal:      `[{"name":"apple-tv"}]`,
			wantLoader:   1,
			checkCacheAs: true,
		},
		{
			name:       "get error from store propagates",
			getKey:     "services:list",
			getErr:     errBackend,
			wantGetErr: true,
		},
		{
			name:       "set error from store propagates",
			setKey:     "services:list",
			setVal:     "val",
			setErr:     errBackend,
			wantSetErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st := newMockStore()
			c := NewWithStore(st, time.Minute)
			for k, v := range tc.seed {
				if err := c.Set(ctx, k, v); err != nil {
					t.Fatalf("seed Set(%q): %v", k, err)
				}
			}
			st.getErr = tc.getErr
			st.setErr = tc.setErr

			if tc.checkCacheAs {
				loaderCalls := 0
				readThrough := func(key string) (string, error) {
					if v, err := c.Get(ctx, key); err == nil {
						return v, nil
					}
					loaderCalls++
					val := tc.wantVal
					if err := c.Set(ctx, key, val); err != nil {
						return "", err
					}
					return val, nil
				}

				got1, err := readThrough(tc.getKey)
				if err != nil {
					t.Fatalf("first readThrough error: %v", err)
				}
				got2, err := readThrough(tc.getKey)
				if err != nil {
					t.Fatalf("second readThrough error: %v", err)
				}
				if got1 != tc.wantVal || got2 != tc.wantVal {
					t.Fatalf("got (%q, %q), want %q", got1, got2, tc.wantVal)
				}
				if loaderCalls != tc.wantLoader {
					t.Fatalf("loaderCalls = %d, want %d", loaderCalls, tc.wantLoader)
				}
				return
			}

			if tc.setKey != "" {
				err := c.Set(ctx, tc.setKey, tc.setVal)
				if (err != nil) != tc.wantSetErr {
					t.Fatalf("Set() error = %v, wantErr %v", err, tc.wantSetErr)
				}
				if tc.wantSetErr {
					return
				}
			}

			got, err := c.Get(ctx, tc.getKey)
			if (err != nil) != tc.wantGetErr {
				t.Fatalf("Get() error = %v, wantErr %v", err, tc.wantGetErr)
			}
			if !tc.wantGetErr && got != tc.wantVal {
				t.Fatalf("Get() = %q, want %q", got, tc.wantVal)
			}
		})
	}
}

func TestCacheTTLExpiry(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name      string
		ttl       time.Duration
		wait      time.Duration
		wantTTL   time.Duration
		wantHit   bool
		wantValue string
	}{
		{
			name:      "hit before ttl expires",
			ttl:       200 * time.Millisecond,
			wait:      0,
			wantTTL:   200 * time.Millisecond,
			wantHit:   true,
			wantValue: "cached",
		},
		{
			name:    "miss after ttl expires",
			ttl:     20 * time.Millisecond,
			wait:    40 * time.Millisecond,
			wantTTL: 20 * time.Millisecond,
			wantHit: false,
		},
		{
			name:      "non-positive ttl falls back to default 60s",
			ttl:       0,
			wait:      0,
			wantTTL:   defaultTTL,
			wantHit:   true,
			wantValue: "default-ttl",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st := newMockStore()
			c := NewWithStore(st, tc.ttl)

			if err := c.Set(ctx, "services:list", tc.wantValue); err != nil {
				t.Fatalf("Set() error = %v", err)
			}
			if st.lastTTL != tc.wantTTL {
				t.Fatalf("Set() passed ttl = %v, want %v", st.lastTTL, tc.wantTTL)
			}
			if tc.wait > 0 {
				time.Sleep(tc.wait)
			}

			got, err := c.Get(ctx, "services:list")
			if tc.wantHit {
				if err != nil {
					t.Fatalf("Get() unexpected error = %v", err)
				}
				if got != tc.wantValue {
					t.Fatalf("Get() = %q, want %q", got, tc.wantValue)
				}
			} else if err == nil {
				t.Fatalf("Get() expected miss after TTL expiry, got %q", got)
			}
		})
	}
}

func TestCacheInvalidateOnWrite(t *testing.T) {
	ctx := context.Background()
	errDel := errors.New("del failed")

	tests := []struct {
		name       string
		seed       map[string]string
		delKey     string
		delErr     error
		checkKey   string
		wantDelErr bool
		wantHit    bool
		wantValue  string
	}{
		{
			name:     "del removes cached entry on write",
			seed:     map[string]string{"services:list": "stale"},
			delKey:   "services:list",
			checkKey: "services:list",
			wantHit:  false,
		},
		{
			name:      "del leaves unrelated keys intact",
			seed:      map[string]string{"services:list": "stale", "other:key": "keep"},
			delKey:    "services:list",
			checkKey:  "other:key",
			wantHit:   true,
			wantValue: "keep",
		},
		{
			name:     "del on missing key succeeds",
			seed:     map[string]string{},
			delKey:   "services:list",
			checkKey: "services:list",
			wantHit:  false,
		},
		{
			name:       "del error from store propagates",
			seed:       map[string]string{"services:list": "stale"},
			delKey:     "services:list",
			delErr:     errDel,
			wantDelErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st := newMockStore()
			c := NewWithStore(st, time.Minute)
			for k, v := range tc.seed {
				if err := c.Set(ctx, k, v); err != nil {
					t.Fatalf("seed Set(%q): %v", k, err)
				}
			}
			st.delErr = tc.delErr

			err := c.Del(ctx, tc.delKey)
			if (err != nil) != tc.wantDelErr {
				t.Fatalf("Del() error = %v, wantErr %v", err, tc.wantDelErr)
			}
			if tc.wantDelErr {
				return
			}

			got, err := c.Get(ctx, tc.checkKey)
			if tc.wantHit {
				if err != nil {
					t.Fatalf("Get(%q) unexpected error = %v", tc.checkKey, err)
				}
				if got != tc.wantValue {
					t.Fatalf("Get(%q) = %q, want %q", tc.checkKey, got, tc.wantValue)
				}
			} else if err == nil {
				t.Fatalf("Get(%q) expected miss after Del, got %q", tc.checkKey, got)
			}
		})
	}
}
