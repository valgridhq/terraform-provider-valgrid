package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	c, err := New(server.URL, "vgt_test", "terraform-provider-valgrid/test")
	if err != nil {
		t.Fatal(err)
	}
	c.backoff = func(int) time.Duration { return time.Millisecond }
	return c
}

func TestNewValidatesConfiguration(t *testing.T) {
	if _, err := New("api.valgrid.io", "key", ""); err == nil {
		t.Error("an endpoint without a scheme is refused")
	}
	if _, err := New("https://api.valgrid.io", "", ""); err == nil {
		t.Error("a missing API key is refused")
	}
}

func TestRequestAndError(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer vgt_test" || !strings.HasPrefix(r.Header.Get("User-Agent"), "terraform-provider-valgrid/") {
			t.Errorf("missing auth or user agent: %v", r.Header)
		}
		switch r.URL.Path {
		case "/v1/namespaces":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["name"] != "prod" || r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("unexpected request body %v", body)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = fmt.Fprint(w, `{"namespace_id":"n1","name":"prod","description":"","config_version":0}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = fmt.Fprint(w, `{"error":{"code":"NAMESPACE_NOT_FOUND","message":"Namespace not found","request_id":"r1"}}`)
		}
	})
	name := "prod"
	ns, err := c.CreateNamespace(context.Background(), NamespaceInput{Name: &name})
	if err != nil || ns.ID != "n1" {
		t.Fatalf("CreateNamespace = %v, %v", ns, err)
	}
	_, err = c.GetNamespace(context.Background(), "missing")
	if !IsNotFound(err) || !strings.Contains(err.Error(), "NAMESPACE_NOT_FOUND") || !strings.Contains(err.Error(), "r1") {
		t.Errorf("GetNamespace error = %v", err)
	}
	if err := c.DeleteNamespace(context.Background(), "missing"); err != nil {
		t.Errorf("deleting what is already gone is not an error: %v", err)
	}
}

func TestRetries(t *testing.T) {
	var calls atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if r.Method == http.MethodGet && n < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = fmt.Fprint(w, `{"team_id":"t1"}`)
	})
	team, err := c.GetTeam(context.Background(), "t1")
	if err != nil || team.ID != "t1" || calls.Load() != 3 {
		t.Fatalf("GetTeam = %v, %v after %d calls", team, err, calls.Load())
	}
	calls.Store(0)
	if _, err := c.CreateTeam(context.Background(), TeamInput{}); err == nil || calls.Load() != 1 {
		t.Errorf("a POST that failed with 503 is not retried: %v after %d calls", err, calls.Load())
	}
}

func TestRateLimit(t *testing.T) {
	const minute = time.Minute
	tests := []struct {
		name       string
		retryAfter string
		refusals   int32 // 429 responses before the request succeeds
		wantErr    bool
		wantCalls  int32
		wantWait   time.Duration
	}{
		{"waits as long as the API asks", "60", 1, false, 2, minute},
		{"keeps waiting when others use up the next minutes", "60", 8, false, 9, 8 * minute},
		{"gives up after ten minutes", "60", 100, true, 11, 10 * minute},
		{"does not wait when the API asks for too long", "3600", 100, true, 1, 0},
		{"waits a second when told zero", "0", 1, false, 2, time.Second},
		{"waits without a header", "", 1, false, 2, defaultRetryAfter},
		{"waits with an unusable header", "soon", 1, false, 2, defaultRetryAfter},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls atomic.Int32
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				var body map[string]string
				_ = json.NewDecoder(r.Body).Decode(&body)
				if body["name"] != "ops" {
					t.Errorf("body = %v, want the same body on every attempt", body)
				}
				if calls.Add(1) <= tt.refusals {
					if tt.retryAfter != "" {
						w.Header().Set("Retry-After", tt.retryAfter)
					}
					w.WriteHeader(http.StatusTooManyRequests)
					_, _ = fmt.Fprint(w, `{"error":{"code":"RATE_LIMIT_EXCEEDED","message":"Rate limit exceeded"}}`)
					return
				}
				w.WriteHeader(http.StatusCreated)
				_, _ = fmt.Fprint(w, `{"team_id":"t1"}`)
			})
			var waited time.Duration
			c.sleep = func(_ context.Context, d time.Duration) error {
				waited += d
				return nil
			}
			name := "ops"
			_, err := c.CreateTeam(context.Background(), TeamInput{Name: &name})
			if (err != nil) != tt.wantErr {
				t.Fatalf("CreateTeam error = %v, want error %v", err, tt.wantErr)
			}
			if err != nil && !strings.Contains(err.Error(), "RATE_LIMIT_EXCEEDED") {
				t.Errorf("error = %v, want the API's error", err)
			}
			if calls.Load() != tt.wantCalls || waited != tt.wantWait {
				t.Errorf("%d calls and %s of waiting, want %d and %s", calls.Load(), waited, tt.wantCalls, tt.wantWait)
			}
		})
	}
}

func TestRateLimitWaitStopsWhenCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
		time.AfterFunc(50*time.Millisecond, cancel)
	})
	start := time.Now()
	if _, err := c.GetTeam(ctx, "t1"); !errors.Is(err, context.Canceled) {
		t.Errorf("GetTeam error = %v, want context canceled", err)
	}
	if waited := time.Since(start); waited > 10*time.Second {
		t.Errorf("canceling took %s", waited)
	}
}

func TestRetryAfterDate(t *testing.T) {
	now := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		date time.Time
		want time.Duration
	}{
		{"ahead", now.Add(42 * time.Second), 42 * time.Second},
		{"past", now.Add(-time.Minute), time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			header := http.Header{"Retry-After": {tt.date.Format(http.TimeFormat)}}
			if got := retryAfter(header, now); got != tt.want {
				t.Errorf("retryAfter = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestListFollowsLinks(t *testing.T) {
	var serverURL string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("limit") != "100" {
			t.Errorf("limit = %q", r.URL.Query().Get("limit"))
		}
		switch r.URL.Query().Get("cursor") {
		case "":
			w.Header().Set("Link", `</v1/teams?cursor=2&limit=100>; rel="next"`)
			_, _ = fmt.Fprint(w, `[{"team_id":"a"}]`)
		case "2":
			w.Header().Set("Link", fmt.Sprintf(`<%s/v1/teams?cursor=3&limit=100>; rel="next"`, serverURL))
			_, _ = fmt.Fprint(w, `[{"team_id":"b"}]`)
		default:
			_, _ = fmt.Fprint(w, `[{"team_id":"c"}]`)
		}
	})
	serverURL = c.base.String()
	teams, err := c.ListTeams(context.Background())
	if err != nil || len(teams) != 3 || teams[2].ID != "c" {
		t.Fatalf("ListTeams = %v, %v", teams, err)
	}
}

func TestListRefusesOtherHosts(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Link", `<https://evil.example/v1/teams?cursor=2>; rel="next"`)
		_, _ = fmt.Fprint(w, `[]`)
	})
	if _, err := c.ListTeams(context.Background()); err == nil || !strings.Contains(err.Error(), "another host") {
		t.Errorf("ListTeams error = %v", err)
	}
}
