package allocator

import (
	"context"
	"errors"

	"github.com/maooz4426/agones-chat/internal/domain/room"
)

var ErrNotFound = errors.New("room not found")

type Allocator interface {
	Allocate(ctx context.Context, id room.ID) (addr string, err error)
	Lookup(ctx context.Context, id room.ID) (addr string, err error)
}
