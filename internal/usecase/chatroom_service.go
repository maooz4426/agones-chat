package usecase

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/maooz4426/agones-chat/internal/domain"
)

type ChatroomConfig struct {
	IdleTimeout    time.Duration
	HealthInterval time.Duration
}

type ChatroomService struct {
	lc   domain.Lifecycle
	cfg  ChatroomConfig
	room *domain.Room

	mu   sync.Mutex
	idle *time.Timer

	once sync.Once
	done chan struct{}
}

func NewChatroomService(lc domain.Lifecycle, cfg ChatroomConfig) *ChatroomService {
	return &ChatroomService{
		lc:   lc,
		cfg:  cfg,
		room: domain.NewRoom(),
		done: make(chan struct{}),
	}
}

// Start は Listen が成功した後に呼ぶ。Agones は Ready を受けた時点で接続を受けられるとみなすため。
func (s *ChatroomService) Start(ctx context.Context) error {
	if err := s.lc.Ready(); err != nil {
		return fmt.Errorf("ready: %w", err)
	}
	s.mu.Lock()
	s.idle = time.AfterFunc(s.cfg.IdleTimeout, s.shutdown)
	s.mu.Unlock()
	go s.healthLoop(ctx)
	return nil
}

func (s *ChatroomService) Join(m domain.Member) error {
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

func (s *ChatroomService) Post(m domain.Member, text string) {
	s.room.Post(m, text)
}

func (s *ChatroomService) Leave(m domain.Member) {
	if s.room.Leave(m) {
		s.shutdown()
	}
}

func (s *ChatroomService) Done() <-chan struct{} {
	return s.done
}

func (s *ChatroomService) healthLoop(ctx context.Context) {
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

func (s *ChatroomService) shutdown() {
	s.once.Do(func() {
		s.room.Close()
		if err := s.lc.Shutdown(); err != nil {
			slog.Error("shutdown failed", "err", err)
		}
		close(s.done)
	})
}
