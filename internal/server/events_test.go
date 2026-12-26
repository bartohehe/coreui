package server

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/bartohehe/coreui/internal/traffic"
)

func TestEvents(t *testing.T) {
	st := fakeStore(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	collector := traffic.NewCollector(st, logger)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	go collector.Run(ctx)
	srv := httptest.NewServer(New(Options{Logger: logger, Store: st, Traffic: collector, UI: fstest.MapFS{}}))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("content type %q", ct)
	}

	// The example data has a query at least every 2 seconds.
	var events []string
	lines := bufio.NewScanner(resp.Body)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		if name, ok := strings.CutPrefix(lines.Text(), "event: "); ok {
			events = append(events, name)
			if name == "log" {
				stop() // must end the stream, or the loop would never finish
			}
		}
	}
	got := strings.Join(events, " ")
	if !strings.HasPrefix(got, "state recent") || !strings.Contains(got, "log") {
		t.Errorf("events: %s", got)
	}
}
