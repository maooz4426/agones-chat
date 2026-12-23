package domain

import (
	"context"
	"errors"
)

var ErrRoomNotFound = errors.New("room not found")

type Allocator interface {
	Allocate(ctx context.Context, id RoomID) (addr string, err error)
	Lookup(ctx context.Context, id RoomID) (addr string, err error)
}
