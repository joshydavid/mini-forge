package deployer

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestNormalizeTeam(t *testing.T) {
	tests := []struct {
		name string
		team string
		want string
	}{
		{
			name: "already lowercase single word",
			team: "platform",
			want: "platform",
		},
		{
			name: "uppercase converted to lowercase",
			team: "Platform",
			want: "platform",
		},
		{
			name: "mixed case with spaces",
			team: "Apple TV",
			want: "apple-tv",
		},
		{
			name: "multiple words with spaces",
			team: "Core Checkout Eng",
			want: "core-checkout-eng",
		},
		{
			name: "already dashed and mixed case",
			team: "Media-Infra Team",
			want: "media-infra-team",
		},
		{
			name: "consecutive spaces become consecutive dashes",
			team: "Team  Alpha",
			want: "team--alpha",
		},
		{
			name: "empty team",
			team: "",
			want: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := NormalizeTeam(tc.team)
			if got != tc.want {
				t.Fatalf("NormalizeTeam(%q) = %q, want %q", tc.team, got, tc.want)
			}
		})
	}
}

func TestImageName(t *testing.T) {
	tests := []struct {
		name     string
		registry string
		team     string
		service  string
		version  string
		wantRepo string
		wantImg  string
	}{
		{
			name:     "standard local registry",
			registry: "localhost:5000",
			team:     "platform",
			service:  "checkout",
			version:  "v1.0.0",
			wantRepo: "localhost:5000/platform/checkout",
			wantImg:  "localhost:5000/platform/checkout:v1.0.0",
		},
		{
			name:     "team with spaces and capitals normalized",
			registry: "localhost:5000",
			team:     "Apple TV",
			service:  "apple-tv",
			version:  "v2.3.1",
			wantRepo: "localhost:5000/apple-tv/apple-tv",
			wantImg:  "localhost:5000/apple-tv/apple-tv:v2.3.1",
		},
		{
			name:     "registry with org namespace",
			registry: "ghcr.io/mini-forge",
			team:     "Core Infra",
			service:  "gateway",
			version:  "sha-9f8e7d",
			wantRepo: "ghcr.io/mini-forge/core-infra/gateway",
			wantImg:  "ghcr.io/mini-forge/core-infra/gateway:sha-9f8e7d",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := &Deployer{Registry: tc.registry}
			if gotRepo := d.ImageRepo(tc.team, tc.service); gotRepo != tc.wantRepo {
				t.Fatalf("ImageRepo() = %q, want %q", gotRepo, tc.wantRepo)
			}
			if gotImg := d.ImageName(tc.team, tc.service, tc.version); gotImg != tc.wantImg {
				t.Fatalf("ImageName() = %q, want %q", gotImg, tc.wantImg)
			}
		})
	}
}

func TestDeploy(t *testing.T) {
	errBoom := errors.New("command failed")

	type cmdCall struct {
		name string
		args []string
	}

	tests := []struct {
		name        string
		team        string
		service     string
		version     string
		failAtCall  int // 1-based index of command to fail, 0 for success
		wantErrPart string
		wantCmds    []cmdCall
	}{
		{
			name:    "full rollout succeeds with normalized team image",
			team:    "Apple TV",
			service: "checkout",
			version: "v1.2.0",
			wantCmds: []cmdCall{
				{name: "podman", args: []string{"build", "-t", "localhost:5000/apple-tv/checkout:v1.2.0", filepath.Join("services", "checkout")}},
				{name: "podman", args: []string{"push", "--tls-verify=false", "localhost:5000/apple-tv/checkout:v1.2.0"}},
				{name: "helm", args: []string{"upgrade", "--install", "checkout-canary", "charts/service", "--set", "name=checkout-canary", "--set", "image=localhost:5000/apple-tv/checkout", "--set", "tag=v1.2.0", "--set", "replicas=1"}},
				{name: "kubectl", args: []string{"rollout", "status", "deployment/checkout-canary", "--timeout=120s"}},
				{name: "helm", args: []string{"upgrade", "--install", "checkout", "charts/service", "--set", "name=checkout", "--set", "image=localhost:5000/apple-tv/checkout", "--set", "tag=v1.2.0"}},
				{name: "kubectl", args: []string{"rollout", "status", "deployment/checkout", "--timeout=120s"}},
				{name: "helm", args: []string{"uninstall", "checkout-canary"}},
			},
		},
		{
			name:        "podman build failure stops without push or helm",
			team:        "Platform",
			service:     "checkout",
			version:     "v1.0.0",
			failAtCall:  1,
			wantErrPart: "podman build",
			wantCmds: []cmdCall{
				{name: "podman", args: []string{"build", "-t", "localhost:5000/platform/checkout:v1.0.0", filepath.Join("services", "checkout")}},
			},
		},
		{
			name:        "canary rollout failure cleans up canary",
			team:        "Platform",
			service:     "checkout",
			version:     "v1.0.0",
			failAtCall:  4,
			wantErrPart: "canary rollout status",
			wantCmds: []cmdCall{
				{name: "podman", args: []string{"build", "-t", "localhost:5000/platform/checkout:v1.0.0", filepath.Join("services", "checkout")}},
				{name: "podman", args: []string{"push", "--tls-verify=false", "localhost:5000/platform/checkout:v1.0.0"}},
				{name: "helm", args: []string{"upgrade", "--install", "checkout-canary", "charts/service", "--set", "name=checkout-canary", "--set", "image=localhost:5000/platform/checkout", "--set", "tag=v1.0.0", "--set", "replicas=1"}},
				{name: "kubectl", args: []string{"rollout", "status", "deployment/checkout-canary", "--timeout=120s"}},
				{name: "helm", args: []string{"uninstall", "checkout-canary"}},
			},
		},
		{
			name:        "stable helm upgrade failure cleans up canary",
			team:        "Platform",
			service:     "checkout",
			version:     "v1.0.0",
			failAtCall:  5,
			wantErrPart: "helm upgrade",
			wantCmds: []cmdCall{
				{name: "podman", args: []string{"build", "-t", "localhost:5000/platform/checkout:v1.0.0", filepath.Join("services", "checkout")}},
				{name: "podman", args: []string{"push", "--tls-verify=false", "localhost:5000/platform/checkout:v1.0.0"}},
				{name: "helm", args: []string{"upgrade", "--install", "checkout-canary", "charts/service", "--set", "name=checkout-canary", "--set", "image=localhost:5000/platform/checkout", "--set", "tag=v1.0.0", "--set", "replicas=1"}},
				{name: "kubectl", args: []string{"rollout", "status", "deployment/checkout-canary", "--timeout=120s"}},
				{name: "helm", args: []string{"upgrade", "--install", "checkout", "charts/service", "--set", "name=checkout", "--set", "image=localhost:5000/platform/checkout", "--set", "tag=v1.0.0"}},
				{name: "helm", args: []string{"uninstall", "checkout-canary"}},
			},
		},
		{
			name:        "canary install failure cleans up partial canary",
			team:        "Platform",
			service:     "checkout",
			version:     "v1.0.0",
			failAtCall:  3,
			wantErrPart: "helm upgrade canary",
			wantCmds: []cmdCall{
				{name: "podman", args: []string{"build", "-t", "localhost:5000/platform/checkout:v1.0.0", filepath.Join("services", "checkout")}},
				{name: "podman", args: []string{"push", "--tls-verify=false", "localhost:5000/platform/checkout:v1.0.0"}},
				{name: "helm", args: []string{"upgrade", "--install", "checkout-canary", "charts/service", "--set", "name=checkout-canary", "--set", "image=localhost:5000/platform/checkout", "--set", "tag=v1.0.0", "--set", "replicas=1"}},
				{name: "helm", args: []string{"uninstall", "checkout-canary"}},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotCmds []cmdCall
			d := &Deployer{
				ChartPath:   "charts/service",
				ServicesDir: "services",
				Registry:    "localhost:5000",
				execFn: func(_ context.Context, name string, args ...string) (string, error) {
					gotCmds = append(gotCmds, cmdCall{name: name, args: args})
					if tc.failAtCall > 0 && len(gotCmds) == tc.failAtCall {
						return "simulated output", errBoom
					}
					return "ok", nil
				},
			}

			err := d.Deploy(context.Background(), tc.team, tc.service, tc.version)
			if tc.wantErrPart != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErrPart) {
					t.Fatalf("Deploy() error = %v, want substring %q", err, tc.wantErrPart)
				}
			} else if err != nil {
				t.Fatalf("Deploy() unexpected error = %v", err)
			}

			if !reflect.DeepEqual(gotCmds, tc.wantCmds) {
				t.Fatalf("commands = %+v, want %+v", gotCmds, tc.wantCmds)
			}
		})
	}
}

func TestBreakerRecovery(t *testing.T) {
	for _, tc := range []struct {
		name     string
		probeErr error
	}{{"successful probe", nil}, {"failed probe", errors.New("probe failed")}} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := NewCircuitBreaker(2, time.Minute)
				failure := errors.New("unavailable")
				call := func(result, want error) {
					t.Helper()
					called := false
					got := b.Call(func() error { called = true; return result })
					if got != want || called != (want != ErrCircuitOpen) {
						t.Fatalf("Call returned %v, called=%v, expected %v", got, called, want)
					}
				}
				call(failure, failure)
				call(nil, nil) // reset consecutive failures
				call(failure, failure)
				call(failure, failure)
				time.Sleep(time.Minute - time.Nanosecond)
				call(nil, ErrCircuitOpen)
				time.Sleep(time.Nanosecond)
				call(tc.probeErr, tc.probeErr)
				call(failure, failure)
				if tc.probeErr != nil {
					call(nil, ErrCircuitOpen)
				} else {
					call(nil, nil)
				}
			})
		})
	}
}

func TestRolloutFailures(t *testing.T) {
	failure := errors.New("command failed")
	for _, tc := range []struct {
		name, failAt string
		want         error
		wantSteps    string
	}{
		{"push fails", "push", failure, "build push"},
		{"open circuit", "", ErrCircuitOpen, "build push checkout-canary uninstall"},
		{"cancel during gate", "deployment/checkout-canary", context.Canceled, "build push checkout-canary deployment/checkout-canary uninstall"},
		{"stable timeout", "deployment/checkout", context.DeadlineExceeded, "build push checkout-canary deployment/checkout-canary checkout deployment/checkout uninstall"},
		{"cleanup fails after promotion", "uninstall", nil, "build push checkout-canary deployment/checkout-canary checkout deployment/checkout uninstall"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			d := Deployer{Breaker: NewCircuitBreaker(1, time.Minute)}
			if tc.want == ErrCircuitOpen {
				d.Breaker.Call(func() error { return failure })
			}
			var steps []string
			d.execFn = func(cmdCtx context.Context, name string, args ...string) (string, error) {
				step := args[0]
				switch step {
				case "upgrade", "rollout":
					step = args[2]
				case "uninstall":
					if name != "helm" || args[1] != "checkout-canary" || cmdCtx.Err() != nil {
						t.Fatalf("invalid cleanup: %s %v (%v)", name, args, cmdCtx.Err())
					}
					if _, ok := cmdCtx.Deadline(); !ok {
						t.Error("cleanup has no deadline")
					}
				}
				steps = append(steps, step)
				if step == tc.failAt {
					if tc.want == context.Canceled {
						cancel()
						return "", cmdCtx.Err()
					}
					if tc.want != nil {
						return "", tc.want
					}
				}
				if step == "uninstall" {
					return "", failure
				} // cleanup must preserve the original outcome
				return "", nil
			}
			err := d.Deploy(ctx, "Platform", "checkout", "v1.0.0")
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if got := strings.Join(steps, " "); got != tc.wantSteps {
				t.Fatalf("steps %q, want %q", got, tc.wantSteps)
			}
		})
	}
}
