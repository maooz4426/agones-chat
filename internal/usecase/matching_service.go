package usecase

import (
	"context"
	"fmt"

	"github.com/maooz4426/agones-chat/internal/domain"
)

type MatchingService struct {
	alloc domain.Allocator
}

func NewMatchingService(a domain.Allocator) *MatchingService {
	return &MatchingService{alloc: a}
}

func (s *MatchingService) Create(ctx context.Context) (domain.RoomID, string, error) {
	id := domain.NewRoomID()
	addr, err := s.alloc.Allocate(ctx, id)
	if err != nil {
		return "", "", fmt.Errorf("allocate room %s: %w", id, err)
	}
	return id, addr, nil
}

func (s *MatchingService) Find(ctx context.Context, id domain.RoomID) (string, error) {
	return s.alloc.Lookup(ctx, id)
}
