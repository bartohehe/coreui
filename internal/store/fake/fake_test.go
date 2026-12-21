package fake

import (
	"errors"
	"testing"
	"time"

	"github.com/bartohehe/coreui/internal/config"
	"github.com/bartohehe/coreui/internal/corefile"
	"github.com/bartohehe/coreui/internal/store"
	"github.com/bartohehe/coreui/internal/zone"
)

// Every file the fixture's Corefile refers to has to be in the fixture.
func TestFixtureIsConsistent(t *testing.T) {
	s, err := New(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	cm, err := s.ConfigMap(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	blocks, err := corefile.Parse(cm.Data[store.CorefileKey])
	if err != nil {
		t.Fatal(err)
	}
	zones := corefile.ZoneFiles(blocks)
	if len(zones) != 2 {
		t.Errorf("got %d zones, want 2: %+v", len(zones), zones)
	}
	for _, z := range zones {
		if cm.Data[z.Key()] == "" {
			t.Errorf("zone %s: key %s is missing", z.Zone, z.Key())
		}
		if _, err := zone.Parse(z.Zone, cm.Data[z.Key()]); err != nil {
			t.Errorf("zone %s: %v", z.Zone, err)
		}
	}
	if cm.Data["static.hosts"] == "" {
		t.Error("static.hosts is missing")
	}
}

func TestApplyDefaultsIsValid(t *testing.T) {
	cfg := config.Default()
	ApplyDefaults(&cfg)
	if err := cfg.Validate(); err != nil {
		t.Error(err)
	}
}

func TestConfigMapReturnsACopy(t *testing.T) {
	s, err := New(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	first, _ := s.ConfigMap(t.Context())
	first.Data[store.CorefileKey] = "changed"
	second, _ := s.ConfigMap(t.Context())
	if second.Data[store.CorefileKey] == "changed" {
		t.Error("changing a returned ConfigMap must not change the store")
	}
}

func TestUpdateConfigMapConflict(t *testing.T) {
	s, err := New(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	before, _ := s.ConfigMap(t.Context())
	after, err := s.UpdateConfigMap(t.Context(), before.ResourceVersion, "key", "first")
	if err != nil || after.Data["key"] != "first" || after.ResourceVersion == before.ResourceVersion {
		t.Fatalf("update: %+v, %v", after, err)
	}
	if _, err := s.UpdateConfigMap(t.Context(), before.ResourceVersion, "key", "second"); !errors.Is(err, store.ErrConflict) {
		t.Errorf("got %v, want ErrConflict", err)
	}
}
