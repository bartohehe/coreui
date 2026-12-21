package server

import (
	"encoding/json"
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
	"github.com/bartohehe/coreui/internal/zone"
)

// zoneHandler serves st with a fixed clock.
func zoneHandler(t *testing.T, st store.Store, readOnly bool) http.Handler {
	t.Helper()
	cfg := config.Default()
	cfg.ReadOnly = readOnly
	return New(Options{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Config: cfg,
		Store:  st,
		UI:     fstest.MapFS{},
		Now:    func() time.Time { return time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC) },
	})
}

func getZone(t *testing.T, h http.Handler, name string) zoneResponse {
	t.Helper()
	rec := get(t, h, "/api/zones/"+name)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: %d %s", name, rec.Code, rec.Body)
	}
	var z zoneResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &z); err != nil {
		t.Fatal(err)
	}
	return z
}

func putZone(t *testing.T, h http.Handler, name string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/zones/"+name, strings.NewReader(string(raw))))
	return rec
}

func TestSaveZone(t *testing.T) {
	st := fakeStore(t)
	h := zoneHandler(t, st, false)
	before := getZone(t, h, "home.arpa")

	records := append(before.Records, zone.Record{Name: "nas", Type: "A", Value: "192.168.1.20"})
	rec := putZone(t, h, "home.arpa", zoneUpdate{before.ResourceVersion, records})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT: %d %s", rec.Code, rec.Body)
	}

	after := getZone(t, h, "home.arpa")
	if len(after.Records) != len(before.Records)+1 {
		t.Errorf("got %d records, want %d", len(after.Records), len(before.Records)+1)
	}
	if after.Serial != 2026122101 || after.Serial != before.NextSerial {
		t.Errorf("serial %d, announced %d", after.Serial, before.NextSerial)
	}
	if after.SOA != before.SOA || after.DefaultTTL != before.DefaultTTL {
		t.Error("SOA timers or default TTL changed")
	}
	if len(before.Losses) != 1 || len(after.Losses) != 0 {
		t.Errorf("losses before %v, after %v", before.Losses, after.Losses)
	}
	cm, _ := st.ConfigMap(t.Context())
	if !strings.Contains(cm.Data["db.k8s.home.arpa"], "2026111401") {
		t.Error("the other zone must stay untouched")
	}

	// Saving again from the old version must fail and change nothing.
	if rec := putZone(t, h, "home.arpa", zoneUpdate{before.ResourceVersion, nil}); rec.Code != http.StatusConflict {
		t.Errorf("stale save: %d, want 409", rec.Code)
	}
	if again := getZone(t, h, "home.arpa"); again.ResourceVersion != after.ResourceVersion {
		t.Error("a rejected save changed the ConfigMap")
	}
}

func TestSaveZoneRejects(t *testing.T) {
	h := zoneHandler(t, fakeStore(t), false)
	version := getZone(t, h, "home.arpa").ResourceVersion

	t.Run("invalid record", func(t *testing.T) {
		rec := putZone(t, h, "home.arpa", zoneUpdate{version, []zone.Record{
			{Name: "ok", Type: "A", Value: "192.168.1.1"},
			{Name: "bad", Type: "A", Value: "nope"},
		}})
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"record":{"index":1,"problem":"value"}`) {
			t.Errorf("%d %s", rec.Code, rec.Body)
		}
	})
	t.Run("unknown zone", func(t *testing.T) {
		if rec := putZone(t, h, "other.test", zoneUpdate{version, nil}); rec.Code != http.StatusNotFound {
			t.Errorf("%d %s", rec.Code, rec.Body)
		}
	})
	t.Run("unknown field", func(t *testing.T) {
		if rec := putZone(t, h, "home.arpa", map[string]any{"recrods": nil}); rec.Code != http.StatusBadRequest {
			t.Errorf("%d %s", rec.Code, rec.Body)
		}
	})
	t.Run("read only", func(t *testing.T) {
		h := zoneHandler(t, fakeStore(t), true)
		if rec := putZone(t, h, "home.arpa", zoneUpdate{version, nil}); rec.Code != http.StatusForbidden {
			t.Errorf("%d %s", rec.Code, rec.Body)
		}
	})
}

func TestZoneProblems(t *testing.T) {
	soa := "$TTL 60\n@ IN SOA ns1 admin 1 2 3 4 5\n"
	st := stubStore{cm: store.ConfigMap{ResourceVersion: "1", Data: map[string]string{
		"Corefile": "a.test, b.test {\n file /zones/shared\n}\nc.test {\n file /zones/missing\n}\nd.test {\n file /zones/broken\n}",
		"shared":   soa,
		"broken":   "ns1 IN A oops\n",
	}}}
	h := zoneHandler(t, st, false)

	if z := getZone(t, h, "a.test"); !z.Shared {
		t.Error("a file used by two zones must be marked as shared")
	}
	if rec := putZone(t, h, "a.test", zoneUpdate{"1", nil}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("saving a shared file: %d", rec.Code)
	}
	if rec := get(t, h, "/api/zones/c.test"); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "zone_file_missing") {
		t.Errorf("missing file: %d %s", rec.Code, rec.Body)
	}
	if rec := get(t, h, "/api/zones/d.test"); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "zone_unreadable") {
		t.Errorf("broken file: %d %s", rec.Code, rec.Body)
	}
}

func TestConfigListsHosts(t *testing.T) {
	rec := get(t, newHandler(t, fakeStore(t)), "/api/config")
	if !strings.Contains(rec.Body.String(), `"hosts":[{"ip":"192.168.1.50","names":["drukarka.home.arpa"]}]`) {
		t.Errorf("body: %s", rec.Body)
	}
}
