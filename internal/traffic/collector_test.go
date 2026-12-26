package traffic

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bartohehe/coreui/internal/store"
)

// scriptedStore lets a test decide what the cluster answers. The methods
// the collector does not use are missing: calling them panics.
type scriptedStore struct {
	store.Store

	mu       sync.Mutex
	corefile string
	pods     []store.Pod
	logErr   error
	metrics  string
	opened   []time.Time // the since argument of every Logs call
	writers  map[string]*io.PipeWriter
}

func (s *scriptedStore) ConfigMap(context.Context) (store.ConfigMap, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return store.ConfigMap{Data: map[string]string{store.CorefileKey: s.corefile}}, nil
}

func (s *scriptedStore) Pods(context.Context) ([]store.Pod, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pods, nil
}

func (s *scriptedStore) Logs(ctx context.Context, pod store.Pod, since time.Time) (io.ReadCloser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.logErr != nil {
		return nil, s.logErr
	}
	r, w := io.Pipe()
	s.opened = append(s.opened, since)
	s.writers[pod.Name] = w
	context.AfterFunc(ctx, func() { _ = w.CloseWithError(ctx.Err()) })
	return r, nil
}

func (s *scriptedStore) Get(context.Context, store.Pod, string, string) (int, io.ReadCloser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.metrics == "" {
		return 0, nil, io.ErrUnexpectedEOF
	}
	return http.StatusOK, io.NopCloser(strings.NewReader(s.metrics)), nil
}

func (s *scriptedStore) set(change func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change()
}

func (s *scriptedStore) write(t *testing.T, pod string, at time.Time, name string) {
	t.Helper()
	s.mu.Lock()
	w := s.writers[pod]
	s.mu.Unlock()
	_, err := fmt.Fprintf(w, "%s [INFO] 192.168.1.20:5 - 1 \"A IN %s. udp 34 false 512\" NOERROR qr,rd,ra 66 0.02s 192.168.1.1:53\n",
		at.UTC().Format(time.RFC3339Nano), name)
	if err != nil {
		t.Fatal(err)
	}
}

const fullCorefile = ".:53 {\n metadata\n log . \"{common} {/forward/upstream}\"\n prometheus :9153\n forward . 192.168.1.1\n}\n"

// start runs a collector inside a synctest bubble, where time only moves
// when every goroutine waits. The tests are exact and take no real time.
func start(t *testing.T, st *scriptedStore) *Collector {
	t.Helper()
	st.writers = map[string]*io.PipeWriter{}
	c := NewCollector(st, slog.New(slog.DiscardHandler))
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { c.Run(ctx); close(done) }()
	t.Cleanup(func() {
		cancel()
		<-done
		synctest.Wait()
	})
	synctest.Wait()
	return c
}

func current(c *Collector) State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state(time.Now())
}

func names(t *testing.T, e Event) string {
	t.Helper()
	var qs []Query
	if err := json.Unmarshal(e.Data, &qs); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, q := range qs {
		out = append(out, q.Name)
	}
	return strings.Join(out, " ")
}

func TestCollectorResumesWithoutRepeating(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := &scriptedStore{corefile: fullCorefile, pods: []store.Pod{{Name: "a", IP: "10.0.0.1"}}}
		c := start(t, st)
		first := time.Now()
		st.write(t, "a", first.Add(-time.Hour), "old.test")
		st.write(t, "a", first, "one.test")

		// The connection drops. The new stream repeats the last line.
		_ = st.writers["a"].Close()
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if len(st.opened) != 2 || !st.opened[0].IsZero() || !st.opened[1].Equal(first) {
			t.Fatalf("streams opened since %v", st.opened)
		}
		st.write(t, "a", first, "one.test")
		st.write(t, "a", time.Now(), "two.test")
		time.Sleep(time.Second)
		synctest.Wait()

		events, _, cancel := c.Subscribe()
		defer cancel()
		if got := names(t, events[1]); got != "old.test one.test two.test" {
			t.Errorf("recent = %q", got)
		}
		if q := c.queries; q[0].Live || !q[1].Live {
			t.Errorf("only new lines are live: %+v", q)
		}
		if s := current(c); s.Log.Status != StatusOK || s.Minute != (Minute{Queries: 2, Clients: 1, Upstream: 2}) {
			t.Errorf("state = %+v", s)
		}
		time.Sleep(2 * time.Minute)
		if s := current(c); s.Minute != (Minute{}) {
			t.Errorf("after a quiet minute: %+v", s.Minute)
		}
	})
}

func TestCollectorFollowsReplacedPods(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := &scriptedStore{corefile: fullCorefile, metrics: "coredns_dns_requests_total 5\n", pods: []store.Pod{{Name: "a", IP: "10.0.0.1"}}}
		c := start(t, st)
		_, events, cancel := c.Subscribe()
		defer cancel()

		st.set(func() {
			st.pods = []store.Pod{{Name: "b", IP: "10.0.0.2"}}
			st.metrics = "coredns_dns_requests_total 9\n"
		})
		time.Sleep(pollInterval)
		synctest.Wait()
		st.write(t, "b", time.Now(), "new.test")
		time.Sleep(flushInterval)
		synctest.Wait()

		if len(c.streams) != 1 || c.streams["b"] == nil || len(c.series) != 1 {
			t.Errorf("streams %v, series %v", c.streams, c.series)
		}
		var got []string
		for len(events) > 0 {
			got = append(got, (<-events).Name)
		}
		if strings.Join(got, " ") != "state log" {
			t.Errorf("events = %v", got)
		}
	})
}

func TestCollectorStatus(t *testing.T) {
	pods := []store.Pod{{Name: "a", IP: "10.0.0.1"}}
	tests := []struct {
		name         string
		store        *scriptedStore
		problem      string
		log, metrics Status
	}{
		{"all works", &scriptedStore{corefile: fullCorefile, pods: pods, metrics: "x 1\n"}, "", StatusOK, StatusOK},
		{"plugins missing", &scriptedStore{corefile: ".:53 {\n forward . 1.1.1.1\n}\n", pods: pods}, "", StatusOff, StatusOff},
		{"metrics on localhost", &scriptedStore{corefile: ".:53 {\n log\n prometheus\n}\n", pods: pods}, "", StatusOK, StatusLocal},
		{"no permission, pod unreachable", &scriptedStore{corefile: fullCorefile, pods: pods, logErr: fmt.Errorf("log: %w", store.ErrForbidden)}, "", StatusForbidden, StatusFailed},
		{"no pods", &scriptedStore{corefile: fullCorefile}, "", StatusNoPods, StatusNoPods},
		{"broken Corefile", &scriptedStore{corefile: ".:53 {\n", pods: pods}, "corefile", StatusOK, StatusOff},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := current(start(t, tt.store))
				if s.Problem != tt.problem || s.Log.Status != tt.log || s.Metrics.Status != tt.metrics {
					t.Errorf("problem %q, log %s, metrics %s", s.Problem, s.Log.Status, s.Metrics.Status)
				}
			})
		})
	}
}

func TestHubDropsSlowSubscribers(t *testing.T) {
	h := hub{subs: map[chan Event]struct{}{}}
	slow, _ := h.subscribe()
	for range queueSize + 1 {
		h.publish(Event{Name: "x"})
	}
	n := 0
	for range slow { // ends because the hub closed the channel
		n++
	}
	if n != queueSize || len(h.subs) != 0 {
		t.Errorf("read %d events, %d subscribers left", n, len(h.subs))
	}

	h.close()
	late, _ := h.subscribe()
	if _, open := <-late; open {
		t.Error("a closed hub must give a closed channel")
	}
}
