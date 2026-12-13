// Command penny serves the JSON API of Penny and, when PENNY_STATIC_DIR is
// set, the built frontend next to it. It also posts the recurring series,
// at startup and once a day.
//
// Exit codes: 0 after a clean stop, 1 on a runtime failure, 2 on a
// configuration error.
//
// `penny healthcheck` is the probe of the image's HEALTHCHECK (the image
// has no shell or curl): it asks the server running next to it for
// GET /healthz and exits 0 when it answers 200, 1 otherwise.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/api"
	"github.com/M4RC02U1F4A4/penny/backend/internal/config"
	"github.com/M4RC02U1F4A4/penny/backend/internal/notify"
	"github.com/M4RC02U1F4A4/penny/backend/internal/push"
	"github.com/M4RC02U1F4A4/penny/backend/internal/recurring"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// version is set at build time (-ldflags "-X main.version=...").
var version = "dev"

const (
	exitRuntime     = 1
	exitConfig      = 2
	shutdownTimeout = 10 * time.Second
	// Well under the HEALTHCHECK's --timeout in the Dockerfile.
	healthcheckTimeout = 3 * time.Second
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck(os.Getenv, os.Stderr, healthcheckTimeout))
	}
	cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, "configuration:", err)
		os.Exit(exitConfig)
	}
	log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, cfg, log); err != nil {
		log.Error("stopped on an error", "error", err)
		os.Exit(exitRuntime)
	}
	log.Info("stopped")
}

func loadConfig() (config.Config, error) {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return config.Config{}, err
	}
	if cfg.StaticDir != "" {
		info, err := os.Stat(cfg.StaticDir)
		if err != nil || !info.IsDir() {
			return config.Config{}, fmt.Errorf("PENNY_STATIC_DIR: %q is not a directory", cfg.StaticDir)
		}
	}
	return cfg, nil
}

func run(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	st, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer func() {
		if err := st.Close(); err != nil {
			log.Error("closing the database failed", "error", err)
		}
	}()

	// Push notifications (issue #156): the VAPID key is made once and kept
	// in the database; messages go out after the daily pass and after a
	// write that moves a budget.
	privateKey, err := st.PushKey(ctx, func() (string, error) {
		k, err := push.NewKeys()
		if err != nil {
			return "", err
		}
		return k.Private(), nil
	})
	if err != nil {
		return fmt.Errorf("push key: %w", err)
	}
	keys, err := push.ParseKeys(privateKey)
	if err != nil {
		return fmt.Errorf("push key: %w", err)
	}
	notifier := &notify.Notifier{Store: st, Sender: &push.Sender{Keys: keys, Client: push.NewClient(), Now: time.Now},
		Loc: cfg.Location, Now: time.Now, Log: log}

	runner := &recurring.Runner{Store: st, Loc: cfg.Location, At: cfg.RecurringAt, Now: time.Now, Log: log, After: notifier.Run}
	background, cancel := context.WithCancel(ctx)
	defer cancel()
	jobDone := make(chan struct{})
	go func() {
		defer close(jobDone)
		runner.Start(background)
	}()
	defer func() { cancel(); <-jobDone }()

	handler := api.New(api.Options{Store: st, Config: cfg, Logger: log, Version: version, PushPublicKey: keys.Public(), Notifier: notifier})

	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", cfg.Listen, err)
	}
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	log.Info("listening", "address", ln.Addr().String(), "version", version)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// healthcheck asks the server at the configured listen address for
// GET /healthz and returns the exit code: 0 when it answers 200 in time, 1
// for anything else, a configuration it cannot read included. Never 2:
// Docker reserves that exit code of a health check.
func healthcheck(getenv func(string) string, stderr io.Writer, timeout time.Duration) int {
	cfg, err := config.Load(getenv)
	if err != nil {
		fmt.Fprintln(stderr, "healthcheck: configuration:", err)
		return 1
	}
	url := "http://" + probeAddress(cfg.Listen) + "/healthz"
	// A Transport of its own: no proxy from the environment, no keep-alive
	// to leave behind.
	client := &http.Client{Timeout: timeout, Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := client.Get(url)
	if err != nil {
		fmt.Fprintln(stderr, "healthcheck:", err)
		return 1
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(stderr, "healthcheck: %s answered %s\n", url, resp.Status)
		return 1
	}
	return 0
}

// probeAddress turns a listen address into one to dial: no host or an
// unspecified one (":8080", "0.0.0.0:8080", "[::]:8080") means this
// machine, reached on its loopback.
func probeAddress(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return listen
	}
	switch ip := net.ParseIP(host); {
	case host == "":
		host = "127.0.0.1"
	case ip != nil && ip.IsUnspecified() && ip.To4() != nil:
		host = "127.0.0.1"
	case ip != nil && ip.IsUnspecified():
		host = "::1"
	}
	return net.JoinHostPort(host, port)
}
