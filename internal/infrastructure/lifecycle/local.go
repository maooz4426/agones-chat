package lifecycle

import (
	"log/slog"

	"github.com/maooz4426/agones-chat/internal/domain/lifecycle"
)

type Local struct {
	logger *slog.Logger
}

var _ lifecycle.Lifecycle = (*Local)(nil)

func NewLocal(logger *slog.Logger) *Local {
	return &Local{logger: logger}
}

func (l *Local) Ready() error {
	l.logger.Info("lifecycle: ready")
	return nil
}

func (l *Local) Health() error {
	l.logger.Debug("lifecycle: health")
	return nil
}

func (l *Local) Shutdown() error {
	l.logger.Info("lifecycle: shutdown")
	return nil
}
