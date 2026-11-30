// Command penny serves the JSON API of Penny and, when PENNY_STATIC_DIR is
// set, the built frontend next to it. It also posts the recurring series,
// at startup and once a day.
//
// Exit codes: 0 after a clean stop, 1 on a runtime failure, 2 on a
// configuration error.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/api"
	"github.com/M4RC02U1F4A4/penny/backend/internal/config"
	"github.com/M4RC02U1F4A4/penny/backend/internal/recurring"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// version is set at build time (-ldflags "-X main.version=...").
var version = "dev"

const (
	exitRuntime     = 1
	exitConfig      = 2
	shutdownTimeout = 10 * time.Second
)

func main() {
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

	runner := &recurring.Runner{Store: st, Loc: cfg.Location, At: cfg.RecurringAt, Now: time.Now, Log: log}
	background, cancel := context.WithCancel(ctx)
	defer cancel()
	jobDone := make(chan struct{})
	go func() {
		defer close(jobDone)
		runner.Start(background)
	}()
	defer func() { cancel(); <-jobDone }()

	handler := api.New(api.Options{Store: st, Config: cfg, Logger: log, Version: version})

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
