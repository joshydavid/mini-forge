package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequireTeam(t *testing.T) {
	tests := []struct {
		name         string
		teamHeader   string
		setHeader    bool
		wantStatus   int
		wantNextCall bool
		wantBody     map[string]string
	}{
		{
			name:         "missing X-Team header returns 401",
			setHeader:    false,
			wantStatus:   http.StatusUnauthorized,
			wantNextCall: false,
			wantBody:     map[string]string{"error": "missing X-Team header"},
		},
		{
			name:         "empty X-Team header returns 401",
			teamHeader:   "",
			setHeader:    true,
			wantStatus:   http.StatusUnauthorized,
			wantNextCall: false,
			wantBody:     map[string]string{"error": "missing X-Team header"},
		},
		{
			name:         "present X-Team header passes request to next handler",
			teamHeader:   "platform",
			setHeader:    true,
			wantStatus:   http.StatusOK,
			wantNextCall: true,
			wantBody:     map[string]string{"ok": "true"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			nextCalled := false
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nextCalled = true
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_ = json.NewEncoder(w).Encode(map[string]string{"ok": "true"})
			})

			req := httptest.NewRequest(http.MethodGet, "/api/v1/services", nil)
			if tc.setHeader {
				req.Header.Set("X-Team", tc.teamHeader)
			}
			rec := httptest.NewRecorder()

			RequireTeam(next).ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if nextCalled != tc.wantNextCall {
				t.Fatalf("nextCalled = %v, want %v", nextCalled, tc.wantNextCall)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Fatalf("Content-Type = %q, want application/json", ct)
			}

			var got map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("unmarshal body: %v", err)
			}
			for k, wantV := range tc.wantBody {
				if got[k] != wantV {
					t.Fatalf("body[%q] = %q, want %q", k, got[k], wantV)
				}
			}
		})
	}
}
