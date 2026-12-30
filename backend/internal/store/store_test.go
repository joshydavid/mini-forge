package store

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type recordedQuery struct {
	sql  string
	args []any
}

type fakeRow struct {
	values []any
	err    error
}

func (r *fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	return assignValues(r.values, dest)
}

type fakeRows struct {
	rows    [][]any
	idx     int
	scanErr error
	rowsErr error
	closed  bool
}

func (r *fakeRows) Close()                                       { r.closed = true }
func (r *fakeRows) Err() error                                   { return r.rowsErr }
func (r *fakeRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *fakeRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *fakeRows) Values() ([]any, error)                       { return nil, nil }
func (r *fakeRows) RawValues() [][]byte                          { return nil }
func (r *fakeRows) Conn() *pgx.Conn                              { return nil }
func (r *fakeRows) TypeMap() *pgtype.Map                         { return nil }

func (r *fakeRows) Next() bool {
	if r.idx < len(r.rows) {
		r.idx++
		return true
	}
	r.closed = true
	return false
}

func (r *fakeRows) Scan(dest ...any) error {
	if r.scanErr != nil {
		return r.scanErr
	}
	return assignValues(r.rows[r.idx-1], dest)
}

func assignValues(src []any, dest []any) error {
	if len(src) != len(dest) {
		return fmt.Errorf("column count mismatch: got %d, want %d", len(src), len(dest))
	}
	for i := range src {
		dv := reflect.ValueOf(dest[i])
		if dv.Kind() != reflect.Ptr || dv.IsNil() {
			return fmt.Errorf("dest[%d] is not a non-nil pointer", i)
		}
		dv.Elem().Set(reflect.ValueOf(src[i]))
	}
	return nil
}

type fakePool struct {
	queryRowFn func(sql string, args ...any) pgx.Row
	queryFn    func(sql string, args ...any) (pgx.Rows, error)
	execFn     func(sql string, args ...any) (pgconn.CommandTag, error)
	calls      []recordedQuery
}

func (p *fakePool) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	p.calls = append(p.calls, recordedQuery{sql: sql, args: args})
	return p.queryRowFn(sql, args...)
}

func (p *fakePool) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	p.calls = append(p.calls, recordedQuery{sql: sql, args: args})
	return p.queryFn(sql, args...)
}

func (p *fakePool) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	p.calls = append(p.calls, recordedQuery{sql: sql, args: args})
	return p.execFn(sql, args...)
}

func TestStoreServices(t *testing.T) {
	now := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)
	errDB := errors.New("db error")

	t.Run("Create", func(t *testing.T) {
		tests := []struct {
			name    string
			rowErr  error
			wantErr bool
		}{
			{name: "inserts and scans service"},
			{name: "propagates query error", rowErr: errDB, wantErr: true},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				pool := &fakePool{
					queryRowFn: func(sql string, args ...any) pgx.Row {
						if tc.rowErr != nil {
							return &fakeRow{err: tc.rowErr}
						}
						return &fakeRow{values: []any{1, "checkout", "https://example.com", "Platform", now, now}}
					},
				}
				st := &Store{pool: pool}

				svc, err := st.Create(context.Background(), "checkout", "https://example.com", "Platform")
				if (err != nil) != tc.wantErr {
					t.Fatalf("Create() err = %v, wantErr %v", err, tc.wantErr)
				}
				if !tc.wantErr && (svc.ID != 1 || svc.Name != "checkout" || svc.OwnerTeam != "Platform") {
					t.Fatalf("unexpected service: %+v", svc)
				}
			})
		}
	})

	t.Run("List", func(t *testing.T) {
		tests := []struct {
			name      string
			rows      *fakeRows
			queryErr  error
			wantCount int
			wantErr   bool
		}{
			{
				name:      "returns empty slice",
				rows:      &fakeRows{},
				wantCount: 0,
			},
			{
				name: "returns multiple services",
				rows: &fakeRows{
					rows: [][]any{
						{1, "apple-tv", "https://a", "Apple TV", now, now},
						{2, "checkout", "https://c", "Platform", now, now},
					},
				},
				wantCount: 2,
			},
			{
				name:     "query error propagates",
				queryErr: errDB,
				wantErr:  true,
			},
			{
				name:    "scan error propagates",
				rows:    &fakeRows{rows: [][]any{{1}}, scanErr: errDB},
				wantErr: true,
			},
			{
				name:    "rows iteration error propagates",
				rows:    &fakeRows{rowsErr: errDB},
				wantErr: true,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				pool := &fakePool{
					queryFn: func(sql string, args ...any) (pgx.Rows, error) {
						if tc.queryErr != nil {
							return nil, tc.queryErr
						}
						return tc.rows, nil
					},
				}
				st := &Store{pool: pool}

				got, err := st.List(context.Background())
				if (err != nil) != tc.wantErr {
					t.Fatalf("List() err = %v, wantErr %v", err, tc.wantErr)
				}
				if !tc.wantErr && len(got) != tc.wantCount {
					t.Fatalf("len(List) = %d, want %d", len(got), tc.wantCount)
				}
			})
		}
	})

	t.Run("GetByName", func(t *testing.T) {
		tests := []struct {
			name    string
			rowErr  error
			wantErr error
		}{
			{name: "returns matching service"},
			{name: "missing service returns ErrNoRows", rowErr: pgx.ErrNoRows, wantErr: pgx.ErrNoRows},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				pool := &fakePool{
					queryRowFn: func(sql string, args ...any) pgx.Row {
						if tc.rowErr != nil {
							return &fakeRow{err: tc.rowErr}
						}
						return &fakeRow{values: []any{3, "checkout", "https://c", "Platform", now, now}}
					},
				}
				st := &Store{pool: pool}

				svc, err := st.GetByName(context.Background(), "checkout")
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("GetByName() err = %v, want %v", err, tc.wantErr)
				}
				if tc.wantErr == nil && svc.ID != 3 {
					t.Fatalf("ID = %d, want 3", svc.ID)
				}
			})
		}
	})
}

func TestStoreDeployments(t *testing.T) {
	now := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)
	errDB := errors.New("pg failure")

	t.Run("CreateDeployment", func(t *testing.T) {
		tests := []struct {
			name           string
			idempKey       string
			insertErr      error
			fallbackErr    error
			wantArgKey     any
			wantFallback   bool
			wantStatus     string
			wantErr        bool
			wantQueryCount int
		}{
			{
				name:           "empty idempotency key passes nil and inserts new row",
				idempKey:       "",
				wantArgKey:     nil,
				wantStatus:     "queued",
				wantQueryCount: 1,
			},
			{
				name:           "non-empty idempotency key inserts new row",
				idempKey:       "key-1",
				wantArgKey:     "key-1",
				wantStatus:     "queued",
				wantQueryCount: 1,
			},
			{
				name:           "conflict returns ErrNoRows then fetches existing deployment by key",
				idempKey:       "key-dup",
				insertErr:      pgx.ErrNoRows,
				wantArgKey:     "key-dup",
				wantFallback:   true,
				wantStatus:     "healthy",
				wantQueryCount: 2,
			},
			{
				name:           "non-conflict insert error returns without fallback",
				idempKey:       "key-err",
				insertErr:      errDB,
				wantArgKey:     "key-err",
				wantErr:        true,
				wantQueryCount: 1,
			},
			{
				name:           "fallback query error propagates",
				idempKey:       "key-dup",
				insertErr:      pgx.ErrNoRows,
				fallbackErr:    errDB,
				wantArgKey:     "key-dup",
				wantFallback:   true,
				wantErr:        true,
				wantQueryCount: 2,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				pool := &fakePool{
					queryRowFn: func(sql string, args ...any) pgx.Row {
						if strings.Contains(sql, "INSERT INTO deployments") {
							if tc.insertErr != nil {
								return &fakeRow{err: tc.insertErr}
							}
							return &fakeRow{values: []any{11, 7, "v1.0.0", args[4], "alice", now}}
						}
						if tc.fallbackErr != nil {
							return &fakeRow{err: tc.fallbackErr}
						}
						return &fakeRow{values: []any{9, 7, "v1.0.0", "healthy", "alice", now}}
					},
				}
				st := &Store{pool: pool}

				got, created, err := st.CreateDeployment(context.Background(), 7, "v1.0.0", "alice", tc.idempKey, "queued")
				if created != (!tc.wantFallback && !tc.wantErr) {
					t.Fatalf("unexpected created = %v", created)
				}
				if pool.calls[0].args[4] != "queued" {
					t.Fatal("initial status not passed to insert")
				}
				if (err != nil) != tc.wantErr {
					t.Fatalf("CreateDeployment() err = %v, wantErr %v", err, tc.wantErr)
				}
				if len(pool.calls) != tc.wantQueryCount {
					t.Fatalf("query count = %d, want %d", len(pool.calls), tc.wantQueryCount)
				}
				if pool.calls[0].args[3] != tc.wantArgKey {
					t.Fatalf("idempotency arg = %#v, want %#v", pool.calls[0].args[3], tc.wantArgKey)
				}
				if !tc.wantErr && got.Status != tc.wantStatus {
					t.Fatalf("Status = %q, want %q", got.Status, tc.wantStatus)
				}
			})
		}
	})

	t.Run("ListLatestAndUpdate", func(t *testing.T) {
		tests := []struct {
			name        string
			listRows    *fakeRows
			listErr     error
			latestErr   error
			updateErr   error
			wantListLen int
			wantErr     bool
		}{
			{
				name: "lists deployments, gets latest, updates status",
				listRows: &fakeRows{
					rows: [][]any{{5, 7, "v2.0.0", "healthy", "bob", now}},
				},
				wantListLen: 1,
			},
			{
				name:    "list query error propagates",
				listErr: errDB,
				wantErr: true,
			},
			{
				name:      "latest ErrNoRows propagates",
				listRows:  &fakeRows{},
				latestErr: pgx.ErrNoRows,
				wantErr:   true,
			},
			{
				name:      "update status error propagates",
				listRows:  &fakeRows{},
				updateErr: errDB,
				wantErr:   true,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				pool := &fakePool{
					queryFn: func(sql string, args ...any) (pgx.Rows, error) {
						if tc.listErr != nil {
							return nil, tc.listErr
						}
						return tc.listRows, nil
					},
					queryRowFn: func(sql string, args ...any) pgx.Row {
						if tc.latestErr != nil {
							return &fakeRow{err: tc.latestErr}
						}
						return &fakeRow{values: []any{5, 7, "v2.0.0", "healthy", "bob", now}}
					},
					execFn: func(sql string, args ...any) (pgconn.CommandTag, error) {
						return pgconn.CommandTag{}, tc.updateErr
					},
				}
				st := &Store{pool: pool}

				deps, err := st.ListDeployments(context.Background(), 7)
				if tc.listErr != nil {
					if err == nil {
						t.Fatalf("expected ListDeployments error")
					}
					return
				}
				if err != nil {
					t.Fatalf("ListDeployments error: %v", err)
				}
				if len(deps) != tc.wantListLen {
					t.Fatalf("len(deps) = %d, want %d", len(deps), tc.wantListLen)
				}

				latest, err := st.LatestDeployment(context.Background(), 7)
				if tc.latestErr != nil {
					if !errors.Is(err, tc.latestErr) {
						t.Fatalf("LatestDeployment err = %v, want %v", err, tc.latestErr)
					}
					return
				}
				if err != nil || latest.Version != "v2.0.0" {
					t.Fatalf("unexpected latest = %+v, err = %v", latest, err)
				}

				err = st.UpdateDeploymentStatus(context.Background(), 5, "healthy")
				if (err != nil) != tc.wantErr {
					t.Fatalf("UpdateDeploymentStatus err = %v, wantErr %v", err, tc.wantErr)
				}
			})
		}
	})
}
