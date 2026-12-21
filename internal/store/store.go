// Package store describes what the panel needs from the cluster. The kube
// package talks to a real cluster; the fake package keeps everything in
// memory for development without one.
package store

import (
	"context"
	"errors"
	"time"
)

// Errors every implementation reports, so that callers do not depend on the
// Kubernetes packages. Check them with errors.Is.
var (
	// ErrConflict means the ConfigMap changed since it was read.
	ErrConflict = errors.New("the ConfigMap was changed by somebody else")
	// ErrNotFound means the object does not exist.
	ErrNotFound = errors.New("not found")
	// ErrForbidden means the panel's account lacks a permission.
	ErrForbidden = errors.New("forbidden")
)

// Store is the panel's view of the CoreDNS deployment.
type Store interface {
	// ConfigMap returns the ConfigMap with the Corefile, zones and hosts.
	ConfigMap(ctx context.Context) (ConfigMap, error)
	// UpdateConfigMap replaces the value of one key and returns the new
	// state. It returns ErrConflict unless resourceVersion is still current.
	UpdateConfigMap(ctx context.Context, resourceVersion, key, value string) (ConfigMap, error)
	// Restart replaces all pods of the deployment, like
	// "kubectl rollout restart".
	Restart(ctx context.Context, now time.Time) error
	// Pods lists the pods of the CoreDNS deployment.
	Pods(ctx context.Context) ([]Pod, error)
}

// CorefileKey is the ConfigMap key with the CoreDNS configuration.
const CorefileKey = "Corefile"

// ConfigMap is the part of a Kubernetes ConfigMap the panel uses.
type ConfigMap struct {
	// ResourceVersion changes with every write. Sending it back with an
	// update lets the API server detect that somebody else wrote first.
	ResourceVersion string
	Data            map[string]string
	Labels          map[string]string
	Annotations     map[string]string
}

// Pod is one CoreDNS pod.
type Pod struct {
	Name     string
	Node     string
	IP       string
	Image    string
	Phase    string
	Ready    bool
	Restarts int
	Created  time.Time
}
