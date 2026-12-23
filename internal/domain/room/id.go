package room

import (
	"crypto/rand"
	"encoding/hex"
)

type ID string

func NewID() ID {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return ID(hex.EncodeToString(b))
}
