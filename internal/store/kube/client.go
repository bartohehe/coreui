// Package kube implements store.Store on a real cluster.
package kube

import (
	"errors"
	"fmt"
	"os"
	"time"

	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// userAgent identifies the panel in the API server's audit log.
const userAgent = "coreui"

// RESTConfig returns the API client configuration and a short description
// of where it came from.
//
// Inside a pod it uses the ServiceAccount token (in-cluster config).
// Elsewhere it follows kubectl's rules: the KUBECONFIG variable (a list of
// files separated by ';' on Windows and ':' elsewhere), or ~/.kube/config,
// and the current context.
func RESTConfig() (*rest.Config, string, error) {
	if os.Getenv("KUBERNETES_SERVICE_HOST") != "" {
		cfg, err := rest.InClusterConfig()
		if err != nil {
			return nil, "", fmt.Errorf("in-cluster config: %w", err)
		}
		return withDefaults(cfg), "in-cluster", nil
	}

	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	loader := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, &clientcmd.ConfigOverrides{})
	cfg, err := loader.ClientConfig()
	if err != nil {
		if clientcmd.IsEmptyConfig(err) || errors.Is(err, clientcmd.ErrEmptyConfig) {
			return nil, "", errors.New("no kubeconfig found: set KUBECONFIG or create ~/.kube/config " +
				"(talosctl kubeconfig), or start with PANEL_FAKE=1")
		}
		return nil, "", fmt.Errorf("kubeconfig: %w", err)
	}

	source := "kubeconfig"
	if raw, err := loader.RawConfig(); err == nil && raw.CurrentContext != "" {
		source = "kubeconfig, context " + raw.CurrentContext
	}
	return withDefaults(cfg), source, nil
}

func withDefaults(cfg *rest.Config) *rest.Config {
	cfg.UserAgent = userAgent
	return cfg
}

// requestTimeout limits a single API call, so that a cluster that is down
// gives an error instead of a page that loads forever. It is not set on the
// rest.Config, because that would also cut off log streams.
const requestTimeout = 10 * time.Second
