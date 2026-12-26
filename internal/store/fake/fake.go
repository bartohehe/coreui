// Package fake is an in-memory store with a fixture that resembles a small
// home network. PANEL_FAKE=1 selects it.
package fake

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"maps"
	"strconv"
	"sync"
	"time"

	"github.com/bartohehe/coreui/internal/config"
	"github.com/bartohehe/coreui/internal/store"
)

//go:embed fixture
var fixture embed.FS

// Store implements store.Store in memory. HTTP handlers run in parallel, so
// a mutex guards every field below it.
type Store struct {
	mu      sync.Mutex
	version int
	data    map[string]string
	pods    []store.Pod
	traffic map[string]*podTraffic // by pod name
}

// New returns a store filled with the fixture.
func New(now time.Time) (*Store, error) {
	data, err := readFixture()
	if err != nil {
		return nil, err
	}
	return &Store{
		version: 1,
		data:    data,
		pods:    newPods("6f8b9c7d4", now.Add(-50*time.Hour)),
		traffic: map[string]*podTraffic{},
	}, nil
}

// newPods returns the two replicas of one rollout.
func newPods(rollout string, created time.Time) []store.Pod {
	pod := func(suffix, ip string) store.Pod {
		return store.Pod{
			Container: "coredns",
			Name:      "coredns-lan-" + rollout + "-" + suffix,
			Node:      "m920q",
			IP:        ip,
			Image:     "coredns/coredns:1.15.0",
			Phase:     "Running",
			Ready:     true,
			Created:   created,
		}
	}
	return []store.Pod{pod("k2xlp", "10.244.0.21"), pod("q8vtn", "10.244.0.22")}
}

func readFixture() (map[string]string, error) {
	files, err := fs.ReadDir(fixture, "fixture")
	if err != nil {
		return nil, fmt.Errorf("fixture: %w", err)
	}
	data := make(map[string]string, len(files))
	for _, f := range files {
		// embed always uses forward slashes, also on Windows.
		b, err := fixture.ReadFile("fixture/" + f.Name())
		if err != nil {
			return nil, fmt.Errorf("fixture: %w", err)
		}
		data[f.Name()] = string(b)
	}
	return data, nil
}

// ConfigMap implements store.Store.
func (s *Store) ConfigMap(context.Context) (store.ConfigMap, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshot(), nil
}

// snapshot must be called with the lock held.
func (s *Store) snapshot() store.ConfigMap {
	return store.ConfigMap{
		ResourceVersion: strconv.Itoa(s.version),
		// A copy, because the caller reads it after the lock is released.
		Data: maps.Clone(s.data),
	}
}

// UpdateConfigMap implements store.Store.
func (s *Store) UpdateConfigMap(_ context.Context, resourceVersion, key, value string) (store.ConfigMap, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if resourceVersion != strconv.Itoa(s.version) {
		return store.ConfigMap{}, store.ErrConflict
	}
	s.data[key] = value
	s.version++
	return s.snapshot(), nil
}

// Restart implements store.Store. The new pods are ready at once.
func (s *Store) Restart(_ context.Context, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Real names carry a hash of the pod template; the time serves as well.
	s.pods = newPods(strconv.FormatInt(now.Unix(), 36), now)
	s.traffic = map[string]*podTraffic{}
	return nil
}

// Pods implements store.Store.
func (s *Store) Pods(context.Context) ([]store.Pod, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]store.Pod(nil), s.pods...), nil
}

// ApplyDefaults fills display settings that match the fixture, so that
// PANEL_FAKE=1 works without any configuration file.
func ApplyDefaults(cfg *config.Config) {
	if cfg.Cluster == "" {
		cfg.Cluster = "m920q"
	}
	if len(cfg.Subnets) == 0 {
		cfg.Subnets = []config.Subnet{{
			Name: "LAN",
			CIDR: "192.168.1.0/24",
			DHCP: "192.168.1.100-192.168.1.199",
			Reserved: []config.Reserved{
				{IP: "192.168.1.1", Label: "router Orange"},
				{IP: "192.168.1.38", Label: "m920q"},
				{IP: "192.168.1.240", Label: "Traefik"},
				{IP: "192.168.1.241", Label: "CoreDNS"},
			},
		}}
	}
}
