package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/bartohehe/coreui/internal/config"
	"github.com/bartohehe/coreui/internal/store"
	"github.com/bartohehe/coreui/internal/store/fake"
	"github.com/bartohehe/coreui/internal/traffic"
)

// stubStore returns fixed answers, for cases the fake store does not cover.
type stubStore struct {
	cm  store.ConfigMap
	err error
}

func (s stubStore) ConfigMap(context.Context) (store.ConfigMap, error) { return s.cm, s.err }
func (s stubStore) UpdateConfigMap(context.Context, string, string, string) (store.ConfigMap, error) {
	return s.cm, s.err
}
func (s stubStore) Restart(context.Context, time.Time) error  { return s.err }
func (s stubStore) Pods(context.Context) ([]store.Pod, error) { return nil, s.err }
func (s stubStore) Logs(context.Context, store.Pod, time.Time) (io.ReadCloser, error) {
	return nil, s.err
}
func (s stubStore) Get(context.Context, store.Pod, string, string) (int, io.ReadCloser, error) {
	return 0, nil, s.err
}

func newHandler(t *testing.T, st store.Store) http.Handler {
	t.Helper()
	cfg := config.Default()
	fake.ApplyDefaults(&cfg)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(Options{
		Logger:  logger,
		Traffic: traffic.NewCollector(st, logger),
		Config:  cfg,
		Store:   st,
		UI:      fstest.MapFS{"index.html": {Data: []byte("<html>panel</html>")}},
		Version: "test",
	})
}

func fakeStore(t *testing.T) store.Store {
	t.Helper()
	s, err := fake.New(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestConfig(t *testing.T) {
	rec := get(t, newHandler(t, fakeStore(t)), "/api/config")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var got configResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Zones) != 2 || got.Zones[0].Name != "home.arpa" || got.Zones[0].Key != "db.home.arpa" || got.Zones[0].Missing {
		t.Errorf("zones: %+v", got.Zones)
	}
	if len(got.Subnets) != 1 || got.Subnets[0].DHCP == nil || got.Subnets[0].DHCP.From.String() != "192.168.1.100" {
		t.Errorf("subnets: %+v", got.Subnets)
	}
	// The embedded Range must be flattened into the reserved entry.
	if !strings.Contains(rec.Body.String(), `{"from":"192.168.1.1","to":"192.168.1.1","label":"router Orange"}`) {
		t.Errorf("unexpected reserved format: %s", rec.Body)
	}
}

func TestConfigSurvivesBrokenCorefile(t *testing.T) {
	st := stubStore{cm: store.ConfigMap{Data: map[string]string{"Corefile": ".:53 {\n errors\n"}}}
	rec := get(t, newHandler(t, st), "/api/config")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"corefileProblem":{`) {
		t.Errorf("status %d: %s", rec.Code, rec.Body)
	}
}

func TestConfigReportsMissingZoneFile(t *testing.T) {
	st := stubStore{cm: store.ConfigMap{Data: map[string]string{"Corefile": "a.test {\n file db.a\n}"}}}
	rec := get(t, newHandler(t, st), "/api/config")
	if !strings.Contains(rec.Body.String(), `"missing":true`) {
		t.Errorf("body: %s", rec.Body)
	}
}

func TestClusterErrors(t *testing.T) {
	h := newHandler(t, stubStore{err: errors.New("secret detail")})
	for path, want := range map[string]int{
		"/healthz":    http.StatusOK, // alive even without a cluster
		"/readyz":     http.StatusServiceUnavailable,
		"/api/config": http.StatusBadGateway,
		"/api/status": http.StatusBadGateway,
	} {
		rec := get(t, h, path)
		if rec.Code != want {
			t.Errorf("%s: status %d, want %d", path, rec.Code, want)
		}
		if strings.Contains(rec.Body.String(), "secret detail") {
			t.Errorf("%s leaks the internal error", path)
		}
	}
}

func TestRouting(t *testing.T) {
	h := newHandler(t, fakeStore(t))
	if rec := get(t, h, "/api/nope"); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "not_found") {
		t.Errorf("unknown API path: %d %s", rec.Code, rec.Body)
	}
	rec := get(t, h, "/")
	if !strings.Contains(rec.Body.String(), "panel") {
		t.Errorf("index: %d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Error("missing Content-Security-Policy")
	}
}

func TestCrossOriginWriteIsRejected(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/anything", strings.NewReader("{}"))
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	newHandler(t, fakeStore(t)).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("status %d, want 403", rec.Code)
	}
}
