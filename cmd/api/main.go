package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"agones.dev/agones/pkg/client/clientset/versioned"
	"k8s.io/client-go/rest"

	"github.com/maooz4426/agones-chat/internal/adapter/httpapi"
	"github.com/maooz4426/agones-chat/internal/adapter/ws"
	"github.com/maooz4426/agones-chat/internal/domain"
	"github.com/maooz4426/agones-chat/internal/infrastructure/agones"
	"github.com/maooz4426/agones-chat/internal/infrastructure/local"
	"github.com/maooz4426/agones-chat/internal/usecase"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	allocatorKind := flag.String("allocator", "local", "allocator implementation: local or agones")
	serverBin := flag.String("server-bin", "./bin/server", "path to the chat server binary (local)")
	namespace := flag.String("namespace", "default", "namespace of the game servers (agones)")
	fleet := flag.String("fleet", "chat-server", "fleet to allocate game servers from (agones)")
	publicHost := flag.String("public-host", "", "host to return to clients instead of the game server address (agones)")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	slog.SetDefault(logger)

	cfg := allocatorConfig{kind: *allocatorKind, serverBin: *serverBin, namespace: *namespace, fleet: *fleet, publicHost: *publicHost}
	if err := run(*addr, cfg, logger); err != nil {
		logger.Error("api failed", "err", err)
		os.Exit(1)
	}
}

func run(addr string, cfg allocatorConfig, logger *slog.Logger) error {
	a, err := newAllocator(cfg, logger)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	svc := usecase.NewMatchingService(a)
	srv := &http.Server{
		Addr:              addr,
		Handler:           httpapi.NewHandler(svc, logger, ws.URL),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", addr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

type allocatorConfig struct {
	kind       string
	serverBin  string
	namespace  string
	fleet      string
	publicHost string
}

func newAllocator(cfg allocatorConfig, logger *slog.Logger) (domain.Allocator, error) {
	switch cfg.kind {
	case "local":
		if _, err := os.Stat(cfg.serverBin); err != nil {
			return nil, fmt.Errorf("server binary: %w", err)
		}
		return local.NewAllocator(cfg.serverBin, logger), nil
	case "agones":
		rc, err := rest.InClusterConfig()
		if err != nil {
			return nil, fmt.Errorf("in-cluster config: %w", err)
		}
		client, err := versioned.NewForConfig(rc)
		if err != nil {
			return nil, fmt.Errorf("agones client: %w", err)
		}
		return agones.NewAllocator(client, cfg.namespace, cfg.fleet, cfg.publicHost), nil
	default:
		return nil, fmt.Errorf("unknown allocator %q", cfg.kind)
	}
}
