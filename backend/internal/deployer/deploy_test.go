package deployer

import (
	"context"
	"errors"
	"net/http"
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

type registryStub func(*http.Request) (*http.Response, error)

func (f registryStub) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func registryStatus(code int) registryStub {
	return func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: code, Body: http.NoBody}, nil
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
				ChartPath:         "charts/service",
				ServicesDir:       "services",
				Registry:          "localhost:5000",
				registryTransport: registryStatus(404),
				execFn: func(_ context.Context, name string, args ...string) (string, error) {
					if name == "helm" && args[0] == "list" {
						return "", nil
					}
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
			d := Deployer{Registry: "localhost:5000", registryTransport: registryStatus(404), Breaker: NewCircuitBreaker(1, time.Minute)}
			if tc.want == ErrCircuitOpen {
				d.Breaker.Call(func() error { return failure })
			}
			var steps []string
			d.execFn = func(cmdCtx context.Context, name string, args ...string) (string, error) {
				if name == "helm" && args[0] == "list" {
					return "", nil
				}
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

func TestPrepareImage(t *testing.T) {
	for _, tc := range []struct {
		name      string
		code      int
		wantBuild bool
		wantErr   bool
	}{
		{"reuse immutable tag", 200, false, false},
		{"new tag", 404, true, false},
		{"registry refused", 403, false, true},
		{"registry unavailable", 503, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var steps []string
			d := Deployer{Registry: "registry:5000", registryTransport: registryStub(func(r *http.Request) (*http.Response, error) {
				if r.Method != "HEAD" || r.URL.String() != "http://registry:5000/v2/apple-tv/checkout/manifests/v2.0.0" {
					t.Errorf("lookup %s %s", r.Method, r.URL)
				}
				if _, ok := r.Context().Deadline(); !ok {
					t.Error("missing lookup deadline")
				}
				return registryStatus(tc.code)(r)
			}), execFn: func(ctx context.Context, name string, args ...string) (string, error) {
				steps = append(steps, name+" "+args[0])
				return "", nil
			}}
			err := d.prepareImage(t.Context(), "Apple TV", "checkout", "v2.0.0")
			if (err != nil) != tc.wantErr {
				t.Fatalf("prepare image: %v", err)
			}
			var want []string
			if tc.wantBuild {
				want = []string{"podman build", "podman push"}
			}
			if !reflect.DeepEqual(steps, want) {
				t.Errorf("steps %v, want %v", steps, want)
			}
		})
	}
}

func TestStableRecovery(t *testing.T) {
	const (
		old      = `{"name":"checkout","version":7,"info":{"status":"deployed"},"config":{"name":"checkout","image":"registry/team/checkout","tag":"v1.0.0"}}`
		promoted = `{"name":"checkout","version":8,"info":{"status":"deployed"},"config":{"name":"checkout","image":"registry/team/checkout","tag":"v2.0.0"}}`
		restored = `{"name":"checkout","version":9,"info":{"status":"deployed"},"config":{"name":"checkout","image":"registry/team/checkout","tag":"v1.0.0"}}`
	)
	failure := errors.New("promotion failed")
	for _, tc := range []struct {
		name                   string
		failUpgrade            bool
		current                string
		rollbackErr, verifyErr error
		final                  string
		want                   error
	}{
		{"rollout failure", false, promoted, nil, nil, restored, ErrRolledBack},
		{"partial upgrade", true, strings.Replace(promoted, "deployed", "failed", 1), nil, nil, restored, ErrRolledBack},
		{"no revision created", true, old, nil, nil, "", failure},
		{"intervening release", false, restored, nil, nil, "", ErrRollbackFailed},
		{"unexpected tag", false, strings.Replace(promoted, "v2.0.0", "v3.0.0", 1), nil, nil, "", ErrRollbackFailed},
		{"invalid status response", false, "{", nil, nil, "", ErrRollbackFailed},
		{"rollback error", false, promoted, errors.New("helm failed"), nil, "", ErrRollbackFailed},
		{"restored deployment unhealthy", false, promoted, nil, errors.New("unready"), "", ErrRollbackFailed},
		{"wrong release after rollback", false, promoted, nil, nil, promoted, ErrRollbackFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var acted, rolled, cleaned, checked bool
			d := Deployer{Registry: "registry", registryTransport: registryStatus(200), Breaker: NewCircuitBreaker(1, time.Minute)}
			d.execFn = func(callCtx context.Context, name string, args ...string) (string, error) {
				if acted {
					if _, ok := callCtx.Deadline(); !ok || callCtx.Err() != nil {
						t.Fatalf("expected fresh bounded context for %s %v", name, args)
					}
				}
				switch name + " " + args[0] {
				case "helm list":
					return "checkout\n", nil
				case "helm status":
					if rolled {
						return tc.final, nil
					}
					if acted {
						return tc.current, nil
					}
					return old, nil
				case "helm upgrade":
					if args[2] == "checkout" && tc.failUpgrade {
						acted = true
						cancel()
						return "", failure
					}
				case "kubectl rollout":
					if args[2] == "deployment/checkout" {
						if rolled {
							return "", tc.verifyErr
						}
						if !checked {
							checked = true
							return "", nil
						}
						acted = true
						cancel()
						return "", failure
					}
				case "helm rollback":
					if strings.Join(args, " ") != "rollback checkout 7 --timeout=120s" || rolled {
						t.Fatalf("invalid rollback %v", args)
					}
					rolled = true
					return "", tc.rollbackErr
				case "helm uninstall":
					cleaned = true
				default:
					t.Fatalf("unexpected command %s %v", name, args)
				}
				return "", nil
			}
			err := d.Deploy(ctx, "team", "checkout", "v2.0.0")
			if !errors.Is(err, failure) || !errors.Is(err, tc.want) || !cleaned {
				t.Fatalf("status %v, want %v, cleaned %v", err, tc.want, cleaned)
			}
			if rolled != (tc.final != "" || tc.rollbackErr != nil || tc.verifyErr != nil) {
				t.Fatalf("rollback attempted=%v", rolled)
			}
		})
	}
}

func TestStablePreflight(t *testing.T) {
	const old = `{"name":"checkout","version":7,"info":{"status":"deployed"},"config":{"name":"checkout","image":"registry/team/checkout","tag":"v1.0.0"}}`
	for _, tc := range []struct {
		name, status string
		listErr      error
	}{
		{"list failed", "", errors.New("forbidden")},
		{"bad status", "{}", nil},
		{"same tag", old, nil},
		{"pending release", strings.Replace(old, "deployed", "pending-upgrade", 1), nil},
		{"unexpected repo", strings.Replace(old, "registry/team", "registry/other", 1), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := Deployer{Registry: "registry", registryTransport: registryStatus(404)}
			d.execFn = func(_ context.Context, name string, args ...string) (string, error) {
				switch name + " " + strings.Join(args, " ") {
				case "helm list --all --short --filter ^checkout$":
					return "checkout", tc.listErr
				case "helm status checkout --output json":
					return tc.status, nil
				default:
					t.Fatalf("unexpected write %s %v", name, args)
					return "", nil
				}
			}
			if err := d.Deploy(t.Context(), "team", "checkout", "v1.0.0"); err == nil {
				t.Fatal("expected preflight error")
			}
		})
	}
}

func TestPromotionPreconditions(t *testing.T) {
	const status = `{"name":"checkout","version":7,"info":{"status":"deployed"},"config":{"name":"checkout","image":"registry/team/checkout","tag":"v1.0.0"}}`
	previous := release{Name: "checkout", Version: 7}
	previous.Info.Status = "deployed"
	previous.Config.Name = "checkout"
	previous.Config.Image = "registry/team/checkout"
	previous.Config.Tag = "v1.0.0"
	for _, tc := range []struct {
		name      string
		readiness error
		snapshot  string
		wantError string
	}{
		{"existing release is healthy", nil, status, ""},
		{"stable unhealthy", errors.New("pods unready"), status, "previous stable rollout status"},
		{"stable changed during canary", nil, strings.Replace(status, "7", "8", 1), "changed before promotion"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var steps []string
			d := Deployer{execFn: func(ctx context.Context, name string, args ...string) (string, error) {
				steps = append(steps, args[0])
				switch args[0] {
				case "rollout":
					return "", tc.readiness
				case "list":
					return "checkout", nil
				case "status":
					return tc.snapshot, nil
				case "upgrade":
					if tc.wantError != "" {
						t.Fatal("unexpected promotion")
					}
				default:
					t.Fatalf("unexpected command %s %v", name, args)
				}
				return "", nil
			}}
			err := d.promote(t.Context(), "checkout", previous.Config.Image, "v2.0.0", previous)
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("promotion error %v, want %s", err, tc.wantError)
				}
			} else if err != nil || strings.Join(steps, " ") != "rollout list status upgrade rollout" {
				t.Fatalf("steps %v, err %v", steps, err)
			}
		})
	}
}
