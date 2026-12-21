package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bartohehe/coreui/internal/store"
)

func send(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(string(raw))))
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestSaveCorefile(t *testing.T) {
	st := fakeStore(t)
	h := zoneHandler(t, st, false)
	before := decode[corefileResponse](t, get(t, h, "/api/corefile"))
	if len(before.Analysis.Blocks) != 3 || len(before.Analysis.Problems) != 0 || !before.Analysis.Reload {
		t.Fatalf("analysis of the fixture: %+v", before.Analysis)
	}

	noReload := ".:53 {\n    errors\n}\n"
	save := func(version, text string) *httptest.ResponseRecorder {
		return send(t, h, http.MethodPut, "/api/corefile", corefileUpdate{version, text})
	}
	first := decode[corefileSaved](t, save(before.ResourceVersion, noReload))
	if first.Text != noReload || first.RestartNeeded {
		t.Errorf("the old Corefile had reload, so it notices the change: %+v", first)
	}
	if rec := save(before.ResourceVersion, before.Text); rec.Code != http.StatusConflict {
		t.Errorf("stale save: %d, want 409", rec.Code)
	}
	second := decode[corefileSaved](t, save(first.ResourceVersion, before.Text))
	if !second.RestartNeeded {
		t.Error("the old Corefile had no reload, so a restart is needed even though the new one has it")
	}
	cm, _ := st.ConfigMap(t.Context())
	if !strings.Contains(cm.Data["db.home.arpa"], "2026122001") {
		t.Error("saving the Corefile must not touch the zones")
	}
}

func TestSaveCorefileRejects(t *testing.T) {
	st := fakeStore(t)
	h := zoneHandler(t, st, false)
	rec := send(t, h, http.MethodPut, "/api/corefile", corefileUpdate{"1", ".:53 {\n    foo\n}\n"})
	if rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), `"corefile":{"code":"unknown","line":2,"detail":"foo"}`) {
		t.Errorf("unknown plugin: %d %s", rec.Code, rec.Body)
	}
	if cm, _ := st.ConfigMap(t.Context()); cm.ResourceVersion != "1" {
		t.Error("a rejected save changed the ConfigMap")
	}
}

func TestAnalyzeCorefile(t *testing.T) {
	h := zoneHandler(t, fakeStore(t), true) // also in read-only mode
	got := decode[corefileAnalysis](t, send(t, h, http.MethodPost, "/api/corefile/analysis", corefileText{"a.test b.test:54 {\n    forward . 1.1.1.1\n    cache 30\n}\n"}))
	if len(got.Blocks) != 1 || got.Blocks[0].Label != "a.test, b.test:54" || got.Reload {
		t.Fatalf("got %+v", got)
	}
	want := stepInfo{Name: "cache", Args: "30", Line: 3, Known: true, Moved: true}
	if got.Blocks[0].Chain[0] != want {
		t.Errorf("first step %+v, want %+v", got.Blocks[0].Chain[0], want)
	}
}

func TestRestart(t *testing.T) {
	st := fakeStore(t)
	before, _ := st.Pods(t.Context())
	if rec := send(t, zoneHandler(t, st, false), http.MethodPost, "/api/rollout-restart", nil); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	after, _ := st.Pods(t.Context())
	if after[0].Name == before[0].Name || !after[0].Created.After(time.Time{}) {
		t.Errorf("pods were not replaced: %+v", after)
	}
}

func TestReadOnlyRejectsEveryWrite(t *testing.T) {
	h := zoneHandler(t, fakeStore(t), true)
	for _, route := range [][2]string{
		{http.MethodPut, "/api/corefile"},
		{http.MethodPost, "/api/rollout-restart"},
		{http.MethodPut, "/api/zones/home.arpa"},
	} {
		if rec := send(t, h, route[0], route[1], nil); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s: %d, want 403", route[0], route[1], rec.Code)
		}
	}
}

func TestConfigReportsArgoCD(t *testing.T) {
	st := stubStore{cm: store.ConfigMap{
		Data:   map[string]string{"Corefile": ".:53 {\n"},
		Labels: map[string]string{"argocd.argoproj.io/instance": "dns"},
	}}
	got := decode[configResponse](t, get(t, zoneHandler(t, st, false), "/api/config"))
	if got.ArgoCD == nil || got.ArgoCD.Certainty != store.ArgoCDCertain || got.ArgoCD.Application != "dns" {
		t.Errorf("argoCD: %+v", got.ArgoCD)
	}
	if got.CorefileProblem == nil || got.CorefileProblem.Line != 1 {
		t.Errorf("corefileProblem: %+v", got.CorefileProblem)
	}
}
