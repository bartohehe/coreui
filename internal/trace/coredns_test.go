package trace

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// These tests compare the analysis with a real CoreDNS 1.15.0 that serves
// the same files. They run only on request, because they need Docker or a
// coredns binary:
//
//	task test:coredns                    (Docker)
//	COREDNS_BIN=/path/to/coredns go test -run CoreDNS ./internal/trace/
//
// COREDNS=docker selects Docker.

func TestCoreDNSFixture(t *testing.T) {
	data := fixture(t)
	addr := startCoreDNS(t, data, "home.arpa")
	compareWithCoreDNS(t, addr, data, [][2]string{
		{"router.home.arpa", "A"},
		{"mymind.home.arpa", "A"},
		{"mymind.home.arpa", "CNAME"},
		{"logiq.home.arpa", "AAAA"},
		{"drukarka.home.arpa", "A"},
		{"drukarka.home.arpa", "AAAA"},
		{"drukarka.home.arpa", "MX"},
		{"nieistnieje.home.arpa", "A"},
		{"router.home.arpa", "MX"},
		{"home.arpa", "SOA"},
		{"home.arpa", "NS"},
		{"home.arpa", "A"},
		{"api.k8s.home.arpa", "A"},
		{"grafana.k8s.home.arpa", "A"},
		{"a.b.k8s.home.arpa", "A"},
		{"grafana.k8s.home.arpa", "TXT"},
		{"k8s.home.arpa", "SOA"},
	})

	// The second query for a name comes from the cache, a second later.
	a, err := NewAnalyzer(data["Corefile"], data)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	r, err := Query(t.Context(), addr, "router.home.arpa", "A")
	if err != nil {
		t.Fatal(err)
	}
	if c := Compare(a.Analyze("router.home.arpa", "A").Prediction, r); c.Cache != CacheHit || c.Age < 1 || !c.Same {
		t.Errorf("second query: %+v", c)
	}
}

func TestCoreDNSLab(t *testing.T) {
	// The block for missing.test would stop CoreDNS from starting.
	corefile, _, _ := strings.Cut(labCorefile, "missing.test")
	data := map[string]string{"Corefile": corefile, "db.lab.test": labZone}
	addr := startCoreDNS(t, data, "lab.test")
	compareWithCoreDNS(t, addr, data, [][2]string{
		{"x.sub.lab.test", "A"},
		{"sub.lab.test", "A"},
		{"c.lab.test", "A"},
		{"b.c.lab.test", "TXT"},
		{"q.wild.lab.test", "A"},
		{"cross.lab.test", "A"},
		{"ext.lab.test", "A"},
		{"loop.lab.test", "A"},
		{"mx.lab.test", "MX"},
		{"lab.test", "NS"},
		{"nope.other.test", "A"},
		{"api.other.test", "A"},
		{"api.other.test", "AAAA"},
		{"example.org", "A"},
	})
}

func compareWithCoreDNS(t *testing.T, addr string, data map[string]string, queries [][2]string) {
	t.Helper()
	a, err := NewAnalyzer(data["Corefile"], data)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range queries {
		an := a.Analyze(q[0], q[1])
		r, err := Query(t.Context(), addr, q[0], q[1])
		if err != nil {
			t.Errorf("%s %s: %v", q[0], q[1], err)
			continue
		}
		// Compare checks what the user sees first; here the other sections
		// must match as well.
		p := an.Prediction.rrs
		known := an.Prediction.Kind != KindForward && !an.Prediction.Partial
		sections := known &&
			(!slices.Equal(sorted(keys(p.ns)), sorted(keys(r.msg.Ns))) || !slices.Equal(sorted(keys(p.extra)), sorted(keys(r.msg.Extra))))
		if c := Compare(an.Prediction, r); !c.Same || c.Cache == CacheHit || sections {
			t.Errorf("%s %s: %+v\npredicted %s %s %q %q\nreal %s %v %q %q", q[0], q[1], c,
				an.Prediction.By, an.Prediction.Rcode, an.Prediction.Answer, an.Prediction.Authority,
				r.Rcode, r.Flags, r.Answer, r.Authority)
			t.Logf("additional: predicted %q, real %q", an.Prediction.Additional, r.Additional)
		}
	}
}

// startCoreDNS serves data and returns the address once zone answers. Ports for health, ready
// and metrics are dropped, because the tests do not need them and they may
// be taken on the machine.
func startCoreDNS(t *testing.T, data map[string]string, zone string) string {
	t.Helper()
	bin, docker := os.Getenv("COREDNS_BIN"), os.Getenv("COREDNS") == "docker"
	if bin == "" && !docker {
		t.Skip("needs COREDNS=docker or COREDNS_BIN, see task test:coredns")
	}
	dir := t.TempDir()
	port := freePort(t)
	corefile := regexp.MustCompile(`(?m)^\s*(health|ready|prometheus)\b.*\n`).ReplaceAllString(data["Corefile"], "")
	listen := "53"
	if !docker {
		// The binary runs on this machine, where /etc/coredns does not exist.
		corefile = strings.ReplaceAll(corefile, "/etc/coredns/", filepath.ToSlash(dir)+"/")
		listen = port
	}
	corefile = regexp.MustCompile(`:53 \{`).ReplaceAllString(corefile, ":"+listen+" {")
	for name, text := range data {
		if name == "Corefile" {
			text = corefile
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	var cmd *exec.Cmd
	if docker {
		name := "coreui-test-" + port
		cmd = exec.CommandContext(ctx, "docker", "run", "--rm", "--name", name,
			"-v", dir+":/etc/coredns:ro",
			"-p", "127.0.0.1:"+port+":53/udp", "-p", "127.0.0.1:"+port+":53/tcp",
			"coredns/coredns:1.15.0", "-conf", "/etc/coredns/Corefile")
		t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	} else {
		cmd = exec.CommandContext(ctx, bin, "-conf", filepath.Join(dir, "Corefile"))
	}
	var out strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		_ = cmd.Wait()
		if t.Failed() {
			t.Logf("CoreDNS output:\n%s", out.String())
		}
	})

	addr := net.JoinHostPort("127.0.0.1", port)
	deadline := time.Now().Add(60 * time.Second) // Docker may pull the image first
	for {
		ctx, stop := context.WithTimeout(t.Context(), 500*time.Millisecond)
		_, err := Query(ctx, addr, zone, "SOA")
		stop()
		if err == nil {
			return addr
		}
		if time.Now().After(deadline) {
			t.Fatalf("CoreDNS does not answer on %s: %v\n%s", addr, err, out.String())
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func sorted(s []string) []string {
	slices.Sort(s)
	return s
}

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, port, _ := net.SplitHostPort(l.LocalAddr().String())
	return port
}
