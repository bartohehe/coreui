// Command coreui serves a web panel for managing CoreDNS in Kubernetes.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"k8s.io/client-go/kubernetes"

	"github.com/bartohehe/coreui/internal/config"
	"github.com/bartohehe/coreui/internal/server"
	"github.com/bartohehe/coreui/internal/store"
	"github.com/bartohehe/coreui/internal/store/fake"
	"github.com/bartohehe/coreui/internal/store/kube"
	"github.com/bartohehe/coreui/internal/traffic"
	"github.com/bartohehe/coreui/web"
)

// version is set at build time: -ldflags "-X main.version=v1.2.3".
var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "coreui:", err)
		os.Exit(1)
	}
}

// run holds the real main logic. Returning an error instead of calling
// os.Exit deep inside lets deferred cleanups run.
func run() error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))

	st, err := openStore(&cfg, logger)
	if err != nil {
		return err
	}

	// The context is canceled on Ctrl+C (os.Interrupt, also on Windows) and
	// on SIGTERM, which Kubernetes sends before it stops the pod.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Reads logs and metrics until the program stops, then closes the event
	// streams of all browsers. Shutdown below would wait for them otherwise.
	collector := traffic.NewCollector(st, logger)
	go collector.Run(ctx)

	srv := &http.Server{
		Addr: cfg.Addr,
		Handler: server.New(server.Options{
			Logger: logger, Config: cfg, Store: st, Traffic: collector, UI: web.Dist(), Version: version,
		}),
		ReadHeaderTimeout: 10 * time.Second,
		// No WriteTimeout on purpose: live events are a long-lived stream.
	}

	// ListenAndServe blocks, so it runs in its own goroutine and reports
	// its result through a buffered channel (buffered so the goroutine can
	// always finish, even if nobody reads the value).
	errCh := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", cfg.Addr, "version", version, "fake", cfg.Fake, "readOnly", cfg.ReadOnly)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Shutdown waits for open requests. One that takes longer is cut off,
	// which is not worth an error.
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

func openStore(cfg *config.Config, logger *slog.Logger) (store.Store, error) {
	if cfg.Fake {
		fake.ApplyDefaults(cfg)
		return fake.New(time.Now())
	}
	restCfg, source, err := kube.RESTConfig()
	if err != nil {
		return nil, err
	}
	logger.Info("kubernetes api", "host", restCfg.Host, "config", source)
	client, err := kubernetes.NewForConfig(restCfg)
	if err != nil {
		return nil, fmt.Errorf("kubernetes client: %w", err)
	}
	return kube.New(client, cfg.Namespace, cfg.ConfigMap, cfg.Deployment), nil
}
