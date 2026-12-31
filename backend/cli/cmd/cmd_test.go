package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestServicesCommand(t *testing.T) {
	tests := []struct {
		name        string
		statusCode  int
		body        string
		badURL      string
		wantOutSub  string
		wantErr     bool
		wantXTeam   string
		wantReqPath string
	}{
		{
			name:        "prints formatted services with healthy checkmark",
			statusCode:  http.StatusOK,
			body:        `[{"id":1,"name":"checkout","owner_team":"Platform","latest_version":"v1.2.0","latest_status":"healthy"}]`,
			wantOutSub:  "✓ healthy",
			wantXTeam:   "platform",
			wantReqPath: "/api/v1/services",
		},
		{
			name:        "prints empty state message when no services exist",
			statusCode:  http.StatusOK,
			body:        `[]`,
			wantOutSub:  "No services yet.",
			wantXTeam:   "platform",
			wantReqPath: "/api/v1/services",
		},
		{
			name:       "invalid json returns decode error",
			statusCode: http.StatusOK,
			body:       `{not-json`,
			wantErr:    true,
		},
		{
			name:    "invalid URL returns request error",
			badURL:  "://bad-url",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			origURL := baseURL
			t.Cleanup(func() { baseURL = origURL })

			var gotPath, gotTeam string
			if tc.badURL != "" {
				baseURL = tc.badURL
			} else {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					gotPath = r.URL.Path
					gotTeam = r.Header.Get("X-Team")
					w.WriteHeader(tc.statusCode)
					_, _ = w.Write([]byte(tc.body))
				}))
				defer srv.Close()
				baseURL = srv.URL
			}

			var out bytes.Buffer
			servicesCmd.SetOut(&out)
			servicesCmd.SetErr(&out)
			t.Cleanup(func() {
				servicesCmd.SetOut(nil)
				servicesCmd.SetErr(nil)
			})

			err := servicesCmd.RunE(servicesCmd, nil)
			if (err != nil) != tc.wantErr {
				t.Fatalf("RunE() error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if gotPath != tc.wantReqPath {
				t.Fatalf("request path = %q, want %q", gotPath, tc.wantReqPath)
			}
			if gotTeam != tc.wantXTeam {
				t.Fatalf("X-Team = %q, want %q", gotTeam, tc.wantXTeam)
			}
			if !strings.Contains(out.String(), tc.wantOutSub) {
				t.Fatalf("output %q missing %q", out.String(), tc.wantOutSub)
			}
		})
	}
}

func TestDeployCommand(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		badURL       string
		wantArgsErr  bool
		wantRunErr   bool
		wantPath     string
		wantIdempKey string
		customKey    string
		replay       bool
		wantVersion  string
		wantOutSub   string
	}{
		{
			name:        "too few arguments rejected by ExactArgs(2)",
			args:        []string{"checkout"},
			wantArgsErr: true,
		},
		{
			name:        "explicit key replays without claiming a new rollout",
			args:        []string{"checkout", "v1.3.0"},
			wantPath:    "/api/v1/services/checkout/deployments",
			wantVersion: "v1.3.0", customKey: "attempt-42", wantIdempKey: "attempt-42", replay: true,
			wantOutSub: "Idempotent retry matched deployment #1. No new rollout started",
		},
		{
			name:         "posts deployment with idempotency key and platform header",
			args:         []string{"checkout", "v1.3.0"},
			wantPath:     "/api/v1/services/checkout/deployments",
			wantIdempKey: "forge-cli-checkout-v1.3.0",
			wantVersion:  "v1.3.0",
			wantOutSub:   "HTTP 201 Created",
		},
		{
			name:       "invalid URL returns request error",
			args:       []string{"checkout", "v1.3.0"},
			badURL:     "://bad-url",
			wantRunErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := deployCmd.Args(deployCmd, tc.args); (err != nil) != tc.wantArgsErr {
				t.Fatalf("Args() error = %v, wantArgsErr %v", err, tc.wantArgsErr)
			}
			if tc.wantArgsErr {
				return
			}

			origURL := baseURL
			t.Cleanup(func() { baseURL = origURL })

			if tc.customKey != "" {
				if err := deployCmd.Flags().Set("idempotency-key", tc.customKey); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { deployCmd.Flags().Set("idempotency-key", "") })
			}
			var gotPath, gotTeam, gotKey, gotCT string
			var gotBody map[string]string
			if tc.badURL != "" {
				baseURL = tc.badURL
			} else {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					gotPath = r.URL.Path
					gotTeam = r.Header.Get("X-Team")
					gotKey = r.Header.Get("Idempotency-Key")
					gotCT = r.Header.Get("Content-Type")
					_ = json.NewDecoder(r.Body).Decode(&gotBody)
					if tc.replay {
						w.Header().Set("Idempotency-Replayed", "true")
						w.WriteHeader(http.StatusOK)
					} else {
						w.WriteHeader(http.StatusCreated)
					}
					_, _ = w.Write([]byte(`{"id":1,"status":"deploying"}`))
				}))
				defer srv.Close()
				baseURL = srv.URL
			}

			var out bytes.Buffer
			deployCmd.SetOut(&out)
			deployCmd.SetErr(&out)
			t.Cleanup(func() {
				deployCmd.SetOut(nil)
				deployCmd.SetErr(nil)
			})

			err := deployCmd.RunE(deployCmd, tc.args)
			if (err != nil) != tc.wantRunErr {
				t.Fatalf("RunE() error = %v, wantRunErr %v", err, tc.wantRunErr)
			}
			if tc.wantRunErr {
				return
			}
			if gotPath != tc.wantPath {
				t.Fatalf("path = %q, want %q", gotPath, tc.wantPath)
			}
			if gotTeam != "platform" || gotCT != "application/json" || gotKey != tc.wantIdempKey {
				t.Fatalf("headers = (X-Team=%q, CT=%q, Idempotency-Key=%q)", gotTeam, gotCT, gotKey)
			}
			if gotBody["version"] != tc.wantVersion || gotBody["deployed_by"] != "forge-cli" {
				t.Fatalf("payload = %+v", gotBody)
			}
			if !strings.Contains(out.String(), tc.wantOutSub) {
				t.Fatalf("output %q missing %q", out.String(), tc.wantOutSub)
			}
		})
	}
}

func TestServiceCommand(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"healthy", `{"name":"checkout","latest_status":"healthy"}`, "✓ healthy"},
		{"failed", `{"name":"checkout","latest_status":"failed"}`, "failed"},
		{"bad response", "{", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != "/api/v1/services/checkout" || r.Header.Get("X-Team") != "platform" {
					t.Error("incorrect service request")
				}
				w.Write([]byte(tc.body))
			}))
			defer server.Close()
			old := baseURL
			defer func() { baseURL = old; serviceCmd.SetOut(nil) }()
			baseURL = server.URL
			var out bytes.Buffer
			serviceCmd.SetOut(&out)
			err := serviceCmd.RunE(serviceCmd, []string{"checkout"})
			if tc.want == "" {
				if err == nil {
					t.Error("expected decode error")
				}
				return
			}
			if err != nil || !strings.Contains(out.String(), "checkout") || !strings.Contains(out.String(), tc.want) {
				t.Errorf("output %q, error %v", out.String(), err)
			}
		})
	}
}
