package chatroom

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/maooz4426/agones-chat/internal/domain/lifecycle"
	"github.com/maooz4426/agones-chat/internal/domain/room"
)

type Config struct {
	IdleTimeout    time.Duration
	HealthInterval time.Duration
}

type Service struct {
	lc   lifecycle.Lifecycle
	cfg  Config
	room *room.Room

	mu   sync.Mutex
	idle *time.Timer

	once sync.Once
	done chan struct{}
}

func New(lc lifecycle.Lifecycle, cfg Config) *Service {
	return &Service{
		lc:   lc,
		cfg:  cfg,
		room: room.New(),
		done: make(chan struct{}),
	}
}

// Start は Listen が成功した後に呼ぶ。Agones は Ready を受けた時点で接続を受けられるとみなすため。
func (s *Service) Start(ctx context.Context) error {
	if err := s.lc.Ready(); err != nil {
		return fmt.Errorf("ready: %w", err)
	}
	s.mu.Lock()
	s.idle = time.AfterFunc(s.cfg.IdleTimeout, s.shutdown)
	s.mu.Unlock()
	go s.healthLoop(ctx)
	return nil
}

func (s *Service) Join(m room.Member) error {
	if err := s.room.Join(m); err != nil {
		return err
	}
	s.mu.Lock()
	if s.idle != nil {
		s.idle.Stop()
	}
	s.mu.Unlock()
	return nil
}

func (s *Service) Post(m room.Member, text string) {
	s.room.Post(m, text)
}

func (s *Service) Leave(m room.Member) {
	if s.room.Leave(m) {
		s.shutdown()
	}
}

func (s *Service) Done() <-chan struct{} {
	return s.done
}

func (s *Service) healthLoop(ctx context.Context) {
	t := time.NewTicker(s.cfg.HealthInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.done:
			return
		case <-t.C:
			if err := s.lc.Health(); err != nil {
				slog.Warn("health failed", "err", err)
			}
		}
	}
}

func (s *Service) shutdown() {
	s.once.Do(func() {
		s.room.Close()
		if err := s.lc.Shutdown(); err != nil {
			slog.Error("shutdown failed", "err", err)
		}
		close(s.done)
	})
}
