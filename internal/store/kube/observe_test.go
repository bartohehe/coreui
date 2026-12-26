package kube

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	k8stesting "k8s.io/client-go/testing"

	"github.com/bartohehe/coreui/internal/store"
)

func TestLogsOptions(t *testing.T) {
	s, client := newStore()
	pod := store.Pod{Name: "coredns-1", Container: "coredns"}
	since := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	for _, at := range []time.Time{{}, since} {
		rc, err := s.Logs(t.Context(), pod, at)
		if err != nil {
			t.Fatal(err)
		}
		_ = rc.Close()
	}

	var got []*corev1.PodLogOptions
	for _, a := range client.Actions() {
		if g, ok := a.(k8stesting.GenericAction); ok && a.GetSubresource() == "log" {
			got = append(got, g.GetValue().(*corev1.PodLogOptions))
		}
	}
	if len(got) != 2 {
		t.Fatalf("got %d log requests, want 2", len(got))
	}
	first, resumed := got[0], got[1]
	if !first.Follow || !first.Timestamps || first.Container != "coredns" || first.SinceTime != nil || *first.TailLines != store.LogTail {
		t.Errorf("first request: %+v", first)
	}
	if resumed.TailLines != nil || !resumed.SinceTime.Time.Equal(since) {
		t.Errorf("resumed request: %+v", resumed)
	}
}

func TestMetrics(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, r.URL.Path)
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	host, port, _ := net.SplitHostPort(u.Host)
	s, _ := newStore()

	rc, err := s.Metrics(t.Context(), store.Pod{Name: "a", IP: host}, port)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(body) != "/metrics" {
		t.Errorf("body = %q", body)
	}

	status = http.StatusNotFound
	if _, err := s.Metrics(t.Context(), store.Pod{Name: "a", IP: host}, port); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("err = %v, want 404", err)
	}
}
