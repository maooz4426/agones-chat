package local

import (
	"log/slog"

	"github.com/maooz4426/agones-chat/internal/domain"
)

type Lifecycle struct {
	logger    *slog.Logger
	allocated chan struct{}
}

var _ domain.Lifecycle = (*Lifecycle)(nil)

func NewLifecycle(logger *slog.Logger) *Lifecycle {
	allocated := make(chan struct{})
	close(allocated)
	return &Lifecycle{logger: logger, allocated: allocated}
}

func (l *Lifecycle) Ready() error {
	l.logger.Info("lifecycle: ready")
	return nil
}

func (l *Lifecycle) Health() error {
	l.logger.Debug("lifecycle: health")
	return nil
}

func (l *Lifecycle) Shutdown() error {
	l.logger.Info("lifecycle: shutdown")
	return nil
}

// Allocated は閉じたチャネルを返す。ローカルではプロセスの起動がルームの割り当てにあたるため。
func (l *Lifecycle) Allocated() <-chan struct{} {
	return l.allocated
}
