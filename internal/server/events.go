package server

import (
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/bartohehe/coreui/internal/traffic"
)

const (
	// heartbeat keeps proxies from closing a quiet connection.
	heartbeat = 20 * time.Second
	// eventTimeout ends connections to browsers that are gone.
	eventTimeout = 10 * time.Second
)

// handleEvents streams the live traffic as Server-Sent Events:
//
//	state   traffic.State, now and every 5 seconds
//	recent  the last 200 queries, once after connecting
//	log     new queries
//
// The browser reconnects on its own and then gets state and recent again.
func (a *api) handleEvents(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no") // nginx would collect the events otherwise

	first, events, cancel := a.traffic.Subscribe()
	defer cancel()

	rc := http.NewResponseController(w)
	// The next request may use the same connection.
	defer func() { _ = rc.SetWriteDeadline(time.Time{}) }()
	send := func(text string) bool {
		// The deadline is for this write only, not for the whole stream.
		// Test recorders do not support it, which is fine.
		_ = rc.SetWriteDeadline(time.Now().Add(eventTimeout))
		if _, err := io.WriteString(w, text); err != nil {
			return false
		}
		return rc.Flush() == nil
	}

	for _, e := range first {
		if !send(format(e)) {
			return
		}
	}
	ticker := time.NewTicker(heartbeat)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case e, open := <-events:
			if !open || !send(format(e)) {
				return
			}
		case <-ticker.C:
			// A line that starts with a colon is a comment.
			if !send(":\n\n") {
				return
			}
		}
	}
}

func format(e traffic.Event) string {
	return fmt.Sprintf("event: %s\ndata: %s\n\n", e.Name, e.Data)
}
