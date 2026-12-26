package traffic

import (
	"errors"
	"slices"
	"time"

	"github.com/bartohehe/coreui/internal/store"
)

// Feed describes one source of data: the query log or the metrics.
type Feed struct {
	Status Status `json:"status"`
	// Missing are the server blocks without the plugin. Their queries stay
	// invisible even when Status is ok.
	Missing []string `json:"missing"`
}

// state must be called with the lock held.
func (c *Collector) state(now time.Time) State {
	s := State{
		Problem:        c.problem,
		Upstreams:      c.setup.upstreams,
		Log:            Feed{Status: c.logStatus(), Missing: orEmpty(c.setup.noLog)},
		Metrics:        Feed{Status: c.metricsStatus(), Missing: orEmpty(c.setup.noMetrics)},
		UpstreamLogged: c.setup.upstreamLogged,
	}
	if s.Metrics.Status == StatusOK {
		s.Rates = rates(c.series)
	}

	c.minute = slices.DeleteFunc(c.minute, func(q seen) bool { return now.Sub(q.at) >= window })
	clients := map[string]bool{}
	for _, q := range c.minute {
		s.Minute.Queries++
		clients[q.client] = true
		switch q.source {
		case SourceCache:
			s.Minute.Cache++
		case SourceUpstream:
			s.Minute.Upstream++
		case SourceLocal:
		}
	}
	s.Minute.Clients = len(clients)
	return s
}

func (c *Collector) logStatus() Status {
	switch {
	case !c.polled && len(c.streams) == 0:
		return StatusWaiting
	case len(c.streams) == 0:
		return StatusNoPods
	}
	open, forbidden, failed := false, false, false
	for _, s := range c.streams {
		open = open || s.logOpen
		forbidden = forbidden || errors.Is(s.logErr, store.ErrForbidden)
		failed = failed || s.logErr != nil
	}
	switch {
	case !open && forbidden:
		return StatusForbidden
	case !open && failed:
		return StatusFailed
	// CoreDNS may still run with an older Corefile, so queries in the log
	// count for more than what the saved one says.
	case len(c.minute) == 0 && c.setup.blocks > 0 && len(c.setup.noLog) == c.setup.blocks:
		return StatusOff
	case !open:
		return StatusWaiting
	}
	return StatusOK
}

func (c *Collector) metricsStatus() Status {
	switch {
	case !c.polled:
		return StatusWaiting
	case c.setup.metricsPort == "" && c.setup.metricsLocal:
		return StatusLocal
	case c.setup.metricsPort == "":
		return StatusOff
	case len(c.streams) == 0:
		return StatusNoPods
	case len(c.series) > 0:
		return StatusOK
	}
	return StatusFailed
}

// orEmpty makes JSON show [] instead of null.
func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
