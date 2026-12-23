package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/maooz4426/agones-chat/internal/adapter/ws"
	"github.com/maooz4426/agones-chat/internal/domain"
	"github.com/maooz4426/agones-chat/internal/infrastructure/agones"
	"github.com/maooz4426/agones-chat/internal/infrastructure/local"
	"github.com/maooz4426/agones-chat/internal/usecase"
)

func main() {
	port := flag.Int("port", 7654, "TCP port to listen on")
	idleTimeout := flag.Duration("idle-timeout", 5*time.Minute, "shut down if nobody joins within this duration after allocation")
	healthInterval := flag.Duration("health-interval", 2*time.Second, "interval between health reports")
	lifecycleKind := flag.String("lifecycle", "local", "lifecycle implementation: local or agones")
	debug := flag.Bool("debug", false, "enable debug logs")
	flag.Parse()

	level := slog.LevelInfo
	if *debug {
		level = slog.LevelDebug
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)

	cfg := usecase.ChatroomConfig{IdleTimeout: *idleTimeout, HealthInterval: *healthInterval}
	if err := run(*port, *lifecycleKind, cfg, logger); err != nil {
		logger.Error("server failed", "err", err)
		os.Exit(1)
	}
}

func run(port int, lifecycleKind string, cfg usecase.ChatroomConfig, logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	lc, err := newLifecycle(lifecycleKind, logger)
	if err != nil {
		return err
	}

	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return err
	}
	logger.Info("listening", "addr", ln.Addr(), "path", ws.Path)

	svc := usecase.NewChatroomService(lc, cfg)
	if err := svc.Start(ctx); err != nil {
		_ = ln.Close()
		return err
	}

	errCh := make(chan error, 1)
	go func() { errCh <- ws.Serve(ln, svc) }()

	select {
	case <-svc.Done():
		logger.Info("room closed")
		return nil
	case <-ctx.Done():
		logger.Info("signal received")
		return nil
	case err := <-errCh:
		return err
	}
}

func newLifecycle(kind string, logger *slog.Logger) (domain.Lifecycle, error) {
	switch kind {
	case "local":
		return local.NewLifecycle(logger), nil
	case "agones":
		return agones.NewLifecycle()
	default:
		return nil, fmt.Errorf("unknown lifecycle %q", kind)
	}
}
