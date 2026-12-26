package traffic

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/bartohehe/coreui/internal/store"
)

const (
	pollInterval = 5 * time.Second
	// flushInterval groups queries, so that a burst does not become a
	// burst of events.
	flushInterval = 250 * time.Millisecond
	// metricsPatience is how long the last measurement of a pod that no
	// longer answers stays in use.
	metricsPatience = 3 * pollInterval
	// liveLimit is how old a log line may be to count as happening now.
	liveLimit = 10 * time.Second
	// bufferSize is how many queries a newly opened tab gets.
	bufferSize = 200
)

// Status says whether one of the two sources of data works.
type Status string

// The values of Status.
const (
	StatusWaiting   Status = "waiting"   // the first data is not here yet
	StatusOK        Status = "ok"        //
	StatusOff       Status = "off"       // the Corefile does not enable the plugin
	StatusLocal     Status = "local"     // metrics only: they listen on localhost inside the pod
	StatusForbidden Status = "forbidden" // logs only: the panel's account may not read them
	StatusFailed    Status = "failed"    // enabled, but cannot be read
	StatusNoPods    Status = "no_pods"   //
)

// State is everything about the traffic except the single queries.
type State struct {
	// Problem is "corefile" when the Corefile is broken and "cluster" when
	// the cluster does not answer. The rest is then out of date.
	Problem   string   `json:"problem"`
	Upstreams []string `json:"upstreams"`
	Log       Feed     `json:"log"`
	Metrics   Feed     `json:"metrics"`
	// UpstreamLogged is false when the log does not tell for certain which
	// queries went to an upstream.
	UpstreamLogged bool `json:"upstreamLogged"`
	// Rates come from the metrics. nil until there are two measurements.
	Rates *Rates `json:"rates"`
	// Minute counts the log lines of the last minute.
	Minute Minute `json:"minute"`
}

// Minute sums up the query log of the last minute.
type Minute struct {
	Queries  int `json:"queries"`
	Clients  int `json:"clients"`
	Cache    int `json:"cache"`
	Upstream int `json:"upstream"`
}

// Collector reads logs and metrics of all pods for as long as Run runs.
type Collector struct {
	store store.Store
	log   *slog.Logger
	hub   hub

	mu      sync.Mutex // guards everything below
	setup   setup
	problem string
	queries []Query // the newest bufferSize, in order of arrival
	pending []Query // not published yet
	minute  []seen
	lastID  uint64
	streams map[string]*stream // by pod name
	series  map[string]series  // by pod name
	polled  bool
}

// seen is what Minute needs to know about a query.
type seen struct {
	at     time.Time
	client string
	source Source
}

// stream is the state of one pod.
type stream struct {
	cancel  context.CancelFunc
	logErr  error
	logOpen bool
}

// NewCollector returns a collector that does nothing until Run is called.
func NewCollector(st store.Store, log *slog.Logger) *Collector {
	return &Collector{
		store:   st,
		log:     log,
		hub:     hub{subs: map[chan Event]struct{}{}},
		setup:   setup{upstreams: []string{}, upstreamLogged: true},
		streams: map[string]*stream{},
		series:  map[string]series{},
	}
}

// Run collects until ctx is canceled and then ends all subscriptions.
func (c *Collector) Run(ctx context.Context) {
	defer c.hub.close()
	poll := time.NewTicker(pollInterval)
	defer poll.Stop()
	flush := time.NewTicker(flushInterval)
	defer flush.Stop()

	c.poll(ctx)
	// Polling may take seconds when a pod does not answer. It runs in its
	// own goroutine so that queries keep flowing; done reports its end.
	done := make(chan struct{}, 1)
	polling := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-flush.C:
			c.flush()
		case <-done:
			polling = false
		case <-poll.C:
			if !polling {
				polling = true
				go func() { c.poll(ctx); done <- struct{}{} }()
			}
		}
	}
}

// Subscribe returns the events that bring a new tab up to date, the channel
// with all later ones and a function that ends the subscription.
func (c *Collector) Subscribe() ([]Event, <-chan Event, func()) {
	// Holding the lock means no query can be published between the copy of
	// the buffer and the subscription.
	c.mu.Lock()
	defer c.mu.Unlock()
	ch, cancel := c.hub.subscribe()
	recent := slices.Clone(c.queries[:len(c.queries)-len(c.pending)])
	// Several pods write at once, and old lines arrive pod by pod.
	slices.SortStableFunc(recent, func(a, b Query) int { return a.Time.Compare(b.Time) })
	if recent == nil {
		recent = []Query{}
	}
	return []Event{newEvent("state", c.state(time.Now())), newEvent("recent", recent)}, ch, cancel
}

func (c *Collector) flush() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.pending) == 0 {
		return
	}
	c.hub.publish(newEvent("log", c.pending))
	c.pending = nil
}

// poll reads the configuration, follows the pods and measures.
func (c *Collector) poll(ctx context.Context) {
	problem := ""
	cm, err := c.store.ConfigMap(ctx)
	var pods []store.Pod
	if err == nil {
		pods, err = c.store.Pods(ctx)
	}
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		c.log.Warn("traffic: read the cluster", "err", err)
		problem = "cluster"
	}

	c.mu.Lock()
	if problem == "" {
		s, err := readSetup(cm.Data[store.CorefileKey])
		if err != nil {
			problem = "corefile" // keep the last setup that was readable
		} else {
			c.setup = s
		}
		c.followPods(ctx, pods)
	}
	c.problem = problem
	port := c.setup.metricsPort
	c.mu.Unlock()

	if port != "" {
		c.measure(ctx, pods, port)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if port == "" {
		clear(c.series)
	}
	c.polled = true
	c.hub.publish(newEvent("state", c.state(time.Now())))
}

// followPods starts a log stream for every new pod and stops those of pods
// that are gone. It must be called with the lock held.
func (c *Collector) followPods(ctx context.Context, pods []store.Pod) {
	current := map[string]bool{}
	for _, p := range pods {
		current[p.Name] = true
		if c.streams[p.Name] == nil {
			streamCtx, cancel := context.WithCancel(ctx)
			s := &stream{cancel: cancel}
			c.streams[p.Name] = s
			go c.follow(streamCtx, p, s)
		}
	}
	for name, s := range c.streams {
		if !current[name] {
			s.cancel()
			delete(c.streams, name)
			delete(c.series, name)
		}
	}
}

// follow reads the log of one pod until ctx is canceled. A stream also ends
// when the container restarts or the connection drops; it is then opened
// again from the last line read.
func (c *Collector) follow(ctx context.Context, pod store.Pod, s *stream) {
	const minWait, maxWait = time.Second, 30 * time.Second
	wait := minWait
	var last time.Time
	for ctx.Err() == nil {
		before := last
		err := c.readLog(ctx, pod, s, &last)
		if ctx.Err() != nil {
			return
		}
		c.setLogState(s, false, err)
		if err != nil {
			c.log.Debug("traffic: log stream", "pod", pod.Name, "err", err)
		}
		if last.After(before) {
			wait = minWait // it worked, so start over with short pauses
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		wait = min(2*wait, maxWait)
	}
}

func (c *Collector) setLogState(s *stream, open bool, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s.logOpen, s.logErr = open, err
}

// readLog reads one stream to its end. last is the time of the newest line.
func (c *Collector) readLog(ctx context.Context, pod store.Pod, s *stream, last *time.Time) error {
	rc, err := c.store.Logs(ctx, pod, *last)
	if err != nil {
		return err
	}
	if rc == nil {
		return errors.New("no log")
	}
	defer func() { _ = rc.Close() }()
	c.setLogState(s, true, nil)

	sc := bufio.NewScanner(rc)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		at, line, ok := splitTime(sc.Text())
		// A resumed stream repeats the lines of its first second.
		if !ok || !at.After(*last) {
			continue
		}
		*last = at
		c.add(pod.Name, at, line, time.Now())
	}
	return sc.Err()
}

// add parses a log line and stores it if it is a query.
func (c *Collector) add(pod string, at time.Time, line string, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	q, ok := ParseLine(line, c.setup.upstreamLogged)
	if !ok {
		return
	}
	c.lastID++
	q.ID, q.Pod, q.Time, q.Live = c.lastID, pod, at, now.Sub(at) < liveLimit
	c.queries = append(c.queries, q)
	c.pending = append(c.pending, q)
	if n := len(c.queries) - bufferSize; n > 0 {
		c.queries = slices.Delete(c.queries, 0, n)
	}
	// A burst larger than the buffer is not worth sending in full.
	if n := len(c.pending) - bufferSize; n > 0 {
		c.pending = slices.Delete(c.pending, 0, n)
	}
	if now.Sub(at) < window {
		c.minute = append(c.minute, seen{at, q.Client, q.Source})
	}
}

// measure reads the metrics of all pods at the same time.
func (c *Collector) measure(ctx context.Context, pods []store.Pod, port string) {
	var wg sync.WaitGroup
	for _, pod := range pods {
		if pod.IP == "" {
			continue // not started yet
		}
		wg.Go(func() {
			counters, err := c.readMetrics(ctx, pod, port)
			now := time.Now()
			c.mu.Lock()
			defer c.mu.Unlock()
			old := c.series[pod.Name]
			if err != nil {
				c.log.Debug("traffic: metrics", "pod", pod.Name, "err", err)
				// One missed answer is no reason to hide the numbers.
				if len(old) > 0 && now.Sub(old[len(old)-1].at) > metricsPatience {
					delete(c.series, pod.Name)
				}
				return
			}
			c.series[pod.Name] = old.add(now, counters)
		})
	}
	wg.Wait()
}

func (c *Collector) readMetrics(ctx context.Context, pod store.Pod, port string) (counters, error) {
	status, body, err := c.store.Get(ctx, pod, port, "/metrics")
	if err != nil {
		return counters{}, err
	}
	defer func() { _ = body.Close() }()
	if status != http.StatusOK {
		return counters{}, fmt.Errorf("HTTP status %d", status)
	}
	return readCounters(body)
}
