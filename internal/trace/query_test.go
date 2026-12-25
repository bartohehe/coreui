package trace

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/miekg/dns"
)

// serve starts a DNS server on a free local port, over UDP and TCP, that
// answers with handle.
func serve(t *testing.T, handle func(w dns.ResponseWriter, r *dns.Msg)) string {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", pc.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	h := dns.HandlerFunc(handle)
	udp := &dns.Server{PacketConn: pc, Handler: h}
	tcp := &dns.Server{Listener: l, Handler: h}
	go func() { _ = udp.ActivateAndServe() }()
	go func() { _ = tcp.ActivateAndServe() }()
	t.Cleanup(func() { _ = udp.Shutdown(); _ = tcp.Shutdown() })
	return pc.LocalAddr().String()
}

func mustRR(t *testing.T, s string) dns.RR {
	t.Helper()
	rr, err := dns.NewRR(s)
	if err != nil {
		t.Fatal(err)
	}
	return rr
}

func TestQueryAndCompare(t *testing.T) {
	home := fixture(t)
	a, err := NewAnalyzer(home["Corefile"], home)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name         string
		qname, qtype string
		reply        func(m *dns.Msg)
		same         bool
		cache        Cache
		age          uint32
		missing      int
		extra        int
		rcode        bool
	}{
		{
			name: "fresh answer", qname: "router.home.arpa", qtype: "A",
			reply: func(m *dns.Msg) {
				m.Authoritative = true
				m.Answer = []dns.RR{mustRR(t, "router.home.arpa. 300 IN A 192.168.1.1")}
				m.Ns = []dns.RR{mustRR(t, "home.arpa. 300 IN NS ns1.home.arpa.")}
			},
			same: true, cache: CacheMiss,
		},
		{
			name: "answer from the cache", qname: "router.home.arpa", qtype: "A",
			reply: func(m *dns.Msg) {
				m.Authoritative = true
				m.Answer = []dns.RR{mustRR(t, "router.home.arpa. 212 IN A 192.168.1.1")}
				m.Ns = []dns.RR{mustRR(t, "home.arpa. 212 IN NS ns1.home.arpa.")}
			},
			same: true, cache: CacheHit, age: 88,
		},
		{
			name: "server still has the old address", qname: "router.home.arpa", qtype: "A",
			reply: func(m *dns.Msg) {
				m.Authoritative = true
				m.Answer = []dns.RR{mustRR(t, "router.home.arpa. 300 IN A 192.168.1.2")}
			},
			cache: CacheMiss, missing: 1, extra: 1,
		},
		{
			name: "name unknown to the server", qname: "router.home.arpa", qtype: "A",
			reply: func(m *dns.Msg) {
				m.Authoritative = true
				m.Rcode = dns.RcodeNameError
				m.Ns = []dns.RR{mustRR(t, "home.arpa. 300 IN SOA ns1.home.arpa. hostmaster.home.arpa. 2026122001 3600 600 604800 60")}
			},
			cache: CacheMiss, missing: 1, rcode: true,
		},
		{
			name: "forward: only aa counts", qname: "github.com", qtype: "A",
			reply: func(m *dns.Msg) {
				m.RecursionAvailable = true
				m.Answer = []dns.RR{mustRR(t, "github.com. 41 IN A 140.82.121.4")}
			},
			same: true, cache: CacheUnknown,
		},
		{
			name: "truncated answer is asked again over TCP", qname: "router.home.arpa", qtype: "A",
			reply: func(m *dns.Msg) {
				m.Authoritative = true
				m.Answer = []dns.RR{mustRR(t, "router.home.arpa. 300 IN A 192.168.1.1")}
				m.Ns = []dns.RR{mustRR(t, "home.arpa. 300 IN NS ns1.home.arpa.")}
			},
			same: true, cache: CacheMiss,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncate := tt.name == "truncated answer is asked again over TCP"
			addr := serve(t, func(w dns.ResponseWriter, r *dns.Msg) {
				m := new(dns.Msg)
				m.SetReply(r)
				if truncate && w.RemoteAddr().Network() == "udp" {
					m.Truncated = true
				} else {
					tt.reply(m)
				}
				_ = w.WriteMsg(m)
			})
			res, err := Query(context.Background(), addr, tt.qname, tt.qtype)
			if err != nil {
				t.Fatal(err)
			}
			if res.TCP != truncate {
				t.Errorf("tcp = %v, want %v", res.TCP, truncate)
			}
			c := Compare(a.Analyze(tt.qname, tt.qtype).Prediction, res)
			if c.Same != tt.same || c.Cache != tt.cache || c.Age != tt.age {
				t.Errorf("same=%v cache=%s age=%d, want same=%v cache=%s age=%d", c.Same, c.Cache, c.Age, tt.same, tt.cache, tt.age)
			}
			if len(c.Missing) != tt.missing || len(c.Extra) != tt.extra || (c.Rcode != nil) != tt.rcode {
				t.Errorf("missing=%q extra=%q rcode=%+v", c.Missing, c.Extra, c.Rcode)
			}
		})
	}
}

func TestQueryShowsFlagsLikeDig(t *testing.T) {
	addr := serve(t, func(w dns.ResponseWriter, r *dns.Msg) {
		m := new(dns.Msg)
		m.SetReply(r)
		m.Authoritative = true
		m.RecursionAvailable = true
		_ = w.WriteMsg(m)
	})
	res, err := Query(context.Background(), addr, "a.test", "A")
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Flags; len(got) != 4 || got[0] != "qr" || got[1] != "aa" || got[2] != "rd" || got[3] != "ra" {
		t.Errorf("flags = %v", got)
	}
	if res.Rcode != "NOERROR" || res.Milliseconds < 0 {
		t.Errorf("rcode = %s, time = %v", res.Rcode, res.Milliseconds)
	}
}

func TestQueryTimesOut(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := Query(ctx, pc.LocalAddr().String(), "a.test", "A"); err == nil {
		t.Error("want an error from a silent server")
	}
}
