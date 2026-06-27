// Command server runs the stateless AI-chat HTTP service.
//
//	go run ./cmd/server            # uses ./config.json (or $LUMIC_CONFIG)
//	go run ./cmd/server health     # probe /healthz, exit 0 if healthy
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/hlop3z/lumic/config"
	"github.com/hlop3z/lumic/httpapi"
)

func main() {
	configPath := os.Getenv("LUMIC_CONFIG")
	if configPath == "" {
		configPath = "config.json"
	}

	// `lumic health` is a self-probe for container HEALTHCHECKs on scratch
	// images, which have no shell or curl. It loads the same config to learn
	// the port, GETs /healthz, and exits non-zero on any failure.
	if len(os.Args) > 1 && os.Args[1] == "health" {
		os.Exit(runHealthCheck(configPath))
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.Load(configPath)
	if err != nil {
		logger.Error("failed to load config", "error", err, "path", configPath)
		os.Exit(1)
	}

	pool, err := httpapi.NewPool(cfg)
	if err != nil {
		logger.Error("failed to build provider pool", "error", err)
		os.Exit(1)
	}
	defer pool.CloseIdle()

	srv := httpapi.NewServer(pool, cfg)
	handler := httpapi.Router(srv, cfg)

	addr := ":" + strconv.Itoa(cfg.Server.Port)
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: time.Duration(cfg.Server.ReadTimeoutMS) * time.Millisecond,
		ReadTimeout:       time.Duration(cfg.Server.ReadTimeoutMS) * time.Millisecond,
		WriteTimeout:      time.Duration(cfg.Server.WriteTimeoutMS) * time.Millisecond,
		IdleTimeout:       time.Duration(cfg.Server.IdleTimeoutMS) * time.Millisecond,
		MaxHeaderBytes:    1 << 20,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", addr, "default_provider", cfg.Defaults.Provider, "providers", len(cfg.Providers))
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()

	select {
	case err := <-serveErr:
		// Failed to start (e.g. port already in use) — fail loudly, not a clean exit.
		logger.Error("server failed to start", "error", err, "addr", addr)
		os.Exit(1)
	case <-ctx.Done():
		logger.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}
}

// runHealthCheck probes the local /healthz endpoint and returns a process exit
// code: 0 when the server reports healthy, 1 otherwise. It is intentionally
// dependency-free (no pool, no logger) so it stays cheap to run on an interval.
func runHealthCheck(configPath string) int {
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "health: load config:", err)
		return 1
	}

	url := "http://127.0.0.1:" + strconv.Itoa(cfg.Server.Port) + "/healthz"
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, "health: build request:", err)
		return 1
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Fprintln(os.Stderr, "health:", err)
		return 1
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "health: unexpected status", resp.StatusCode)
		return 1
	}
	return 0
}
