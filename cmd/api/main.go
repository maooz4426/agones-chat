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

	"github.com/maooz4426/agones-chat/internal/adapter/httpapi"
	"github.com/maooz4426/agones-chat/internal/adapter/ws"
	"github.com/maooz4426/agones-chat/internal/infrastructure/allocator"
	"github.com/maooz4426/agones-chat/internal/usecase"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	serverBin := flag.String("server-bin", "./bin/server", "path to the chat server binary")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	slog.SetDefault(logger)

	if err := run(*addr, *serverBin, logger); err != nil {
		logger.Error("api failed", "err", err)
		os.Exit(1)
	}
}

func run(addr, serverBin string, logger *slog.Logger) error {
	if _, err := os.Stat(serverBin); err != nil {
		return fmt.Errorf("server binary: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	svc := usecase.NewMatchingService(allocator.NewLocal(serverBin, logger))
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
