package traffic

import (
	"encoding/json"
	"sync"
)

// Event is one Server-Sent Event: a name and its data as JSON.
type Event struct {
	Name string
	Data []byte
}

func newEvent(name string, v any) Event {
	// Marshal only fails on types JSON cannot hold; ours are plain structs.
	b, _ := json.Marshal(v)
	return Event{Name: name, Data: b}
}

// hub passes events on to every open browser tab.
type hub struct {
	mu     sync.Mutex
	closed bool
	subs   map[chan Event]struct{}
}

// queueSize is how many events may wait for a slow connection.
const queueSize = 64

func (h *hub) publish(e Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- e:
		default:
			// The queue is full. Skipping one event would leave a hole, so
			// the connection ends; the browser reconnects and starts over
			// with a complete state.
			delete(h.subs, ch)
			close(ch)
		}
	}
}

// subscribe returns a channel of events and a function that ends the
// subscription. A closed channel means that the stream is over.
func (h *hub) subscribe() (<-chan Event, func()) {
	ch := make(chan Event, queueSize)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		close(ch)
		return ch, func() {}
	}
	h.subs[ch] = struct{}{}
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.subs, ch)
	}
}

// close ends all streams, so that the HTTP server can shut down.
func (h *hub) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for ch := range h.subs {
		delete(h.subs, ch)
		close(ch)
	}
}
