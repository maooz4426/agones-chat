package domain

import (
	"crypto/rand"
	"encoding/hex"
)

type RoomID string

func NewRoomID() RoomID {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return RoomID(hex.EncodeToString(b))
}
