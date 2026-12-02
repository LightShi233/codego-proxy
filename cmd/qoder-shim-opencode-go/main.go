package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/LightShi233/codego-proxy/internal/config"
	"github.com/LightShi233/codego-proxy/internal/server"
	"github.com/LightShi233/codego-proxy/internal/version"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	store, err := config.LoadStore(config.DefaultPath())
	if err != nil {
		logger.Error("failed to load settings", "error", err)
		os.Exit(1)
	}
	cfg := store.Get()
	if cfg.APIKey == "" {
		logger.Warn("no OpenCode Go API key configured yet; open the dashboard to add one")
	}

	srv := server.New(store)
	httpServer := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 30 * time.Second,
		// Streaming responses are long-lived; per-request contexts bound them.
		WriteTimeout: 0,
		IdleTimeout:  120 * time.Second,
	}
	logger.Info("qoder-shim-opencode-go starting",
		"version", version.Version,
		"addr", "http://"+cfg.Addr(),
		"dashboard", "http://"+cfg.Addr()+"/dashboard",
		"upstream", cfg.UpstreamBase,
	)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
