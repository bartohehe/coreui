package fake

import (
	"strings"
	"testing"
	"time"

	"github.com/bartohehe/coreui/internal/store"
)

func TestAnswerFollowsTheConfigMap(t *testing.T) {
	s, err := New(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	pod := s.pods[0].Name
	for _, tt := range []struct{ name, want string }{
		{"mymind.home.arpa", " NOERROR qr,aa,rd "},
		{"drukarka.home.arpa", " NOERROR qr,aa,rd "},
		{"wpad.home.arpa", " NXDOMAIN qr,aa,rd "},
		{"example.com", " " + upstreamAddress},
		{"example.com", " -"}, // from the cache now
	} {
		line := s.answer(pod, tt.name, "A", now)
		for strings.Contains(line, "SERVFAIL") {
			// The generator fails some forwarded queries on purpose.
			line = s.answer(pod, tt.name, "A", now)
		}
		if !strings.Contains(line, tt.want) {
			t.Errorf("%s: %q does not contain %q", tt.name, line, tt.want)
		}
	}

	if _, _, err := s.Get(t.Context(), store.Pod{Name: pod}, "9153", "/metrics"); err != nil {
		t.Error(err)
	}
	cm, _ := s.ConfigMap(t.Context())
	if _, err := s.UpdateConfigMap(t.Context(), cm.ResourceVersion, store.CorefileKey, ".:53 {\n forward . 1.1.1.1\n}\n"); err != nil {
		t.Fatal(err)
	}
	if line := s.answer(pod, "example.com", "A", now); line != "" {
		t.Errorf("a block without log wrote %q", line)
	}
	if _, _, err := s.Get(t.Context(), store.Pod{Name: pod}, "9153", "/metrics"); err == nil {
		t.Error("metrics without the prometheus plugin")
	}
}
