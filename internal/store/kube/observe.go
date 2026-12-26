package kube

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bartohehe/coreui/internal/store"
)

// Logs implements store.Store. It has no timeout, because the stream stays
// open for as long as the pod runs.
func (s *Store) Logs(ctx context.Context, pod store.Pod, since time.Time) (io.ReadCloser, error) {
	opts := &corev1.PodLogOptions{Container: pod.Container, Follow: true, Timestamps: true}
	if since.IsZero() {
		tail := int64(store.LogTail)
		opts.TailLines = &tail
	} else {
		// The API cuts this to whole seconds, so lines may come twice.
		t := metav1.NewTime(since)
		opts.SinceTime = &t
	}
	rc, err := s.client.CoreV1().Pods(s.namespace).GetLogs(pod.Name, opts).Stream(ctx)
	if err != nil {
		return nil, translate("log of pod "+pod.Name, err)
	}
	return rc, nil
}

// metricsClient talks to pods directly. Pod addresses are only reachable
// inside the cluster, so the proxy settings of the environment are ignored.
var metricsClient = &http.Client{
	Timeout:   3 * time.Second,
	Transport: &http.Transport{Proxy: nil, IdleConnTimeout: time.Minute},
}

// Metrics implements store.Store.
func (s *Store) Metrics(ctx context.Context, pod store.Pod, port string) (io.ReadCloser, error) {
	url := "http://" + net.JoinHostPort(pod.IP, port) + "/metrics"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("metrics of pod %s: %w", pod.Name, err)
	}
	resp, err := metricsClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("metrics of pod %s: %w", pod.Name, err)
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("metrics of pod %s: %s", pod.Name, resp.Status)
	}
	return resp.Body, nil
}
