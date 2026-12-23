package matching

import (
	"context"
	"fmt"

	"github.com/maooz4426/agones-chat/internal/domain/allocator"
	"github.com/maooz4426/agones-chat/internal/domain/room"
)

type Service struct {
	alloc allocator.Allocator
}

func New(a allocator.Allocator) *Service {
	return &Service{alloc: a}
}

func (s *Service) Create(ctx context.Context) (room.ID, string, error) {
	id := room.NewID()
	addr, err := s.alloc.Allocate(ctx, id)
	if err != nil {
		return "", "", fmt.Errorf("allocate room %s: %w", id, err)
	}
	return id, addr, nil
}

func (s *Service) Find(ctx context.Context, id room.ID) (string, error) {
	return s.alloc.Lookup(ctx, id)
}
