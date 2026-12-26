package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/bartohehe/coreui/internal/store"
)

// probedStore has three pods: one works, one is not ready, one is silent.
type probedStore struct{ stubStore }

func (probedStore) Pods(context.Context) ([]store.Pod, error) {
	return []store.Pod{{Name: "good", IP: "10.0.0.1"}, {Name: "bad", IP: "10.0.0.2"}, {Name: "silent", IP: "10.0.0.3"}, {Name: "new"}}, nil
}

func (probedStore) Get(_ context.Context, pod store.Pod, _, _ string) (int, io.ReadCloser, error) {
	switch pod.Name {
	case "good":
		return http.StatusOK, io.NopCloser(strings.NewReader("OK")), nil
	case "bad":
		return http.StatusServiceUnavailable, io.NopCloser(strings.NewReader("kubernetes\n")), nil
	case "silent":
		return 0, nil, errors.New("timeout")
	}
	panic("a pod without an address must not be asked")
}

func TestEndpoints(t *testing.T) {
	st := probedStore{stubStore{cm: store.ConfigMap{Data: map[string]string{"Corefile": ". {\n ready\n prometheus\n}\n"}}}}
	rec := get(t, newHandler(t, st), "/api/endpoints")
	var got endpointsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := []endpointInfo{
		{Plugin: "ready", Addr: ":8181", Path: "/ready", Checks: []endpointCheck{
			{"good", 200, ""}, {"bad", 503, "kubernetes"}, {"silent", 0, ""}, {"new", 0, ""},
		}},
		{Plugin: "prometheus", Addr: "localhost:9153", Path: "/metrics", Local: true, Checks: []endpointCheck{}},
	}
	if !reflect.DeepEqual(got.Endpoints, want) {
		t.Errorf("got  %+v\nwant %+v", got.Endpoints, want)
	}
}

func TestDevices(t *testing.T) {
	rec := get(t, newHandler(t, fakeStore(t)), "/api/devices")
	for _, want := range []string{`"192.168.1.38":"m920q.home.arpa"`, `"192.168.1.50":"drukarka.home.arpa"`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s is missing in %s", want, rec.Body)
		}
	}
}
