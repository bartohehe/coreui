package server

import (
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"testing/fstest"

	"github.com/miekg/dns"

	"github.com/bartohehe/coreui/internal/config"
	"github.com/bartohehe/coreui/internal/store"
	"github.com/bartohehe/coreui/internal/trace"
)

// traceHandler serves the fixture and sends real queries to dnsAddress.
func traceHandler(t *testing.T, st store.Store, dnsAddress string) http.Handler {
	t.Helper()
	cfg := config.Default()
	cfg.Fake = true
	cfg.ReadOnly = true
	cfg.DNSAddress = dnsAddress
	return New(Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Config: cfg, Store: st, UI: fstest.MapFS{}})
}

// dnsServer answers every query for router.home.arpa with an old address.
func dnsServer(t *testing.T) string {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &dns.Server{PacketConn: pc, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, r *dns.Msg) {
		m := new(dns.Msg)
		m.SetReply(r)
		m.Authoritative = true
		rr, _ := dns.NewRR("router.home.arpa. 300 IN A 192.168.1.99")
		m.Answer = []dns.RR{rr}
		_ = w.WriteMsg(m)
	})}
	go func() { _ = srv.ActivateAndServe() }()
	t.Cleanup(func() { _ = srv.Shutdown() })
	return pc.LocalAddr().String()
}

func TestTraceComparesWithTheServer(t *testing.T) {
	h := traceHandler(t, fakeStore(t), dnsServer(t))
	got := decode[traceResponse](t, send(t, h, http.MethodPost, "/api/trace", traceRequest{"Router.Home.Arpa.", "A"}))
	if got.Analysis == nil || got.Analysis.Name != "router.home.arpa" || got.Analysis.Prediction.By != "file" {
		t.Fatalf("analysis: %+v", got.Analysis)
	}
	if got.Response == nil || got.Comparison == nil {
		t.Fatalf("no response: %+v", got)
	}
	if got.Comparison.Same || len(got.Comparison.Missing) != 1 || len(got.Comparison.Extra) != 1 {
		t.Errorf("comparison: %+v", got.Comparison)
	}
}

func TestTraceWithoutServer(t *testing.T) {
	h := traceHandler(t, fakeStore(t), "")
	got := decode[traceResponse](t, send(t, h, http.MethodPost, "/api/trace", traceRequest{"github.com", "AAAA"}))
	if got.QueryError != "no_server" || got.Response != nil || got.Comparison != nil {
		t.Errorf("got %+v", got)
	}
	if got.Analysis.Prediction.Kind != trace.KindForward {
		t.Errorf("prediction: %+v", got.Analysis.Prediction)
	}
}

func TestTraceRejectsBadInput(t *testing.T) {
	h := traceHandler(t, fakeStore(t), "")
	for _, req := range []traceRequest{{" ", "A"}, {"a..b", "A"}, {"router.home.arpa", "ANY"}} {
		if rec := send(t, h, http.MethodPost, "/api/trace", req); rec.Code != http.StatusBadRequest {
			t.Errorf("%+v: status %d, want 400", req, rec.Code)
		}
	}
}

func TestTraceWithBrokenCorefile(t *testing.T) {
	st := fakeStore(t)
	cm, _ := st.ConfigMap(t.Context())
	if _, err := st.UpdateConfigMap(t.Context(), cm.ResourceVersion, store.CorefileKey, ".:53 {\n"); err != nil {
		t.Fatal(err)
	}
	got := decode[traceResponse](t, send(t, traceHandler(t, st, ""), http.MethodPost, "/api/trace", traceRequest{"a.test", "A"}))
	if got.Analysis != nil || got.Corefile == nil || got.Corefile.Line != 1 {
		t.Errorf("got %+v", got)
	}
}
