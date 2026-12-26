package corefile

import (
	"slices"
	"testing"
)

func TestEndpoints(t *testing.T) {
	blocks, err := Parse(`home.arpa {
    prometheus :9153
}
. {
    prometheus :9153
    prometheus
    ready 127.0.0.1:8181
    health {
        lameduck 5s
    }
}
other.test {
    health :8099
    ready broken
}
`)
	if err != nil {
		t.Fatal(err)
	}
	want := []Endpoint{
		{"health", ":8080", "8080", "/health", false},
		{"health", ":8099", "8099", "/health", false},
		{"ready", "127.0.0.1:8181", "8181", "/ready", true},
		{"prometheus", ":9153", "9153", "/metrics", false},
		{"prometheus", "localhost:9153", "9153", "/metrics", true},
	}
	if got := Endpoints(blocks); !slices.Equal(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}
