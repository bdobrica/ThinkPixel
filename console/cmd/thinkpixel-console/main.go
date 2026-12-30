package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/bdobrica/ThinkPixel/console/internal/api"
	"github.com/bdobrica/ThinkPixel/console/internal/auth"
	"github.com/bdobrica/ThinkPixel/console/internal/clients"
	"github.com/bdobrica/ThinkPixel/console/internal/config"
	"github.com/bdobrica/ThinkPixel/console/internal/webassets"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("invalid console configuration", "error", err)
		os.Exit(1)
	}
	verifier, err := auth.NewVerifier(cfg.OIDCIssuer, cfg.OIDCAudience, cfg.OIDCCAFile)
	if err != nil {
		logger.Error("failed to initialize token verifier", "error", err)
		os.Exit(1)
	}
	staticFS, err := webassets.FS()
	if err != nil {
		logger.Error("failed to load embedded frontend assets", "error", err)
		os.Exit(1)
	}
	srv := api.NewServer(cfg, verifier, auth.NewSessionStore(), clients.NewBundle(cfg), staticFS)
	httpServer := &http.Server{
		Addr:              cfg.ListenAddress,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
	}()
	logger.Info("thinkpixel-console started", "address", cfg.ListenAddress)
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("thinkpixel-console exited with error", "error", err)
		os.Exit(1)
	}
}
