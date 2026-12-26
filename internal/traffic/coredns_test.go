package traffic

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/miekg/dns"

	"github.com/bartohehe/coreui/internal/corefile"
)

// TestCoreDNSLogAndMetrics reads what a real CoreDNS 1.15.0 writes. It runs
// only on request, see internal/trace/coredns_test.go and "task
// test:coredns".
func TestCoreDNSLogAndMetrics(t *testing.T) {
	bin, docker := os.Getenv("COREDNS_BIN"), os.Getenv("COREDNS") == "docker"
	if bin == "" && !docker {
		t.Skip("needs COREDNS=docker or COREDNS_BIN, see task test:coredns")
	}
	dnsPort, metricsPort, upstreamPort := freePort(t), freePort(t), freePort(t)
	healthPort, readyPort := freePort(t), freePort(t)
	// The last block plays the upstream, so the test needs no internet. It
	// drops the aa flag, because a recursive server does not set it.
	text := fmt.Sprintf(`home.arpa:%[1]s {
    metadata
    log . "{common} {/forward/upstream}"
    prometheus :%[2]s
    hosts {
        192.168.1.50 drukarka.home.arpa
    }
}
.:%[1]s {
    metadata
    health :%[4]s
    ready :%[5]s
    log . "{common} {/forward/upstream}"
    prometheus :%[2]s
    cache 60
    forward . 127.0.0.1:%[3]s
}
example.com:%[3]s {
    header {
        response clear aa
    }
    hosts {
        192.0.2.1 example.com
    }
}
`, dnsPort, metricsPort, upstreamPort, healthPort, readyPort)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Corefile"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, bin, "-conf", filepath.Join(dir, "Corefile"))
	if docker {
		name := "coreui-traffic-" + dnsPort
		cmd = exec.CommandContext(ctx, "docker", "run", "--rm", "--name", name, "-v", dir+":/etc/coredns:ro",
			"-p", "127.0.0.1:"+dnsPort+":"+dnsPort+"/udp", "-p", "127.0.0.1:"+metricsPort+":"+metricsPort+"/tcp",
			"-p", "127.0.0.1:"+healthPort+":"+healthPort+"/tcp", "-p", "127.0.0.1:"+readyPort+":"+readyPort+"/tcp",
			"coredns/coredns:1.15.0", "-conf", "/etc/coredns/Corefile")
		t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); _ = cmd.Wait() })
	lines := make(chan string, 100)
	go func() {
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()

	ask := func(name string) error {
		m := new(dns.Msg).SetQuestion(name, dns.TypeA)
		c := dns.Client{Timeout: 500 * time.Millisecond}
		_, _, err := c.Exchange(m, "127.0.0.1:"+dnsPort)
		return err
	}
	// Docker may have to pull the image first.
	for deadline := time.Now().Add(time.Minute); ask("ready.home.arpa.") != nil; time.Sleep(200 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("CoreDNS does not answer")
		}
	}
	before := scrape(t, metricsPort)

	// The addresses and paths the status view asks.
	blocks, err := corefile.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	endpoints := corefile.Endpoints(blocks)
	if len(endpoints) != 3 {
		t.Errorf("endpoints: %+v", endpoints)
	}
	for _, e := range endpoints {
		resp, err := http.Get("http://127.0.0.1:" + e.Port + e.Path)
		if err != nil {
			t.Error(err)
			continue
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("%s: %s", e.Plugin, resp.Status)
		}
	}

	for _, want := range []struct {
		name, rcode string
		source      Source
	}{
		{"drukarka.home.arpa", "NOERROR", SourceLocal},
		{"example.com", "NOERROR", SourceUpstream},
		{"example.com", "NOERROR", SourceCache},
	} {
		if err := ask(want.name + "."); err != nil {
			t.Fatal(err)
		}
		q := nextQuery(t, lines, want.name)
		if q.Rcode != want.rcode || q.Source != want.source || q.Guessed || q.Type != "A" || q.Proto != "udp" {
			t.Errorf("%s: got %+v, want source %s", want.name, q, want.source)
		}
	}

	after := scrape(t, metricsPort)
	if n := after.requests - before.requests; n != 3 {
		t.Errorf("counted %g requests, want 3", n)
	}
	if after.cacheHits != 1 || after.upstream != 1 || after.upstreamSecond <= 0 || after.rcodes["NOERROR"] < 3 {
		t.Errorf("counters: %+v", after)
	}
}

func nextQuery(t *testing.T, lines <-chan string, name string) Query {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case line := <-lines:
			t.Log(line)
			if q, ok := ParseLine(line, true); ok && q.Name == name {
				return q
			}
		case <-timeout:
			t.Fatalf("no log line for %s", name)
		}
	}
}

func scrape(t *testing.T, port string) counters {
	t.Helper()
	resp, err := http.Get("http://127.0.0.1:" + port + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	c, err := readCounters(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	return port
}
