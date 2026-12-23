package domain

import (
	"errors"
	"sync"
)

var ErrRoomClosed = errors.New("room is closed")

type Member interface {
	Name() string
	// Deliver はロックを持ったまま呼ばれるので、ブロックしてはいけない。
	Deliver(Message)
}

type Room struct {
	mu      sync.Mutex
	members map[Member]struct{}
	closed  bool
}

func NewRoom() *Room {
	return &Room{members: make(map[Member]struct{})}
}

func (r *Room) Join(m Member) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return ErrRoomClosed
	}
	r.members[m] = struct{}{}
	r.broadcast(Message{Type: MessageTypeSystem, Text: m.Name() + "が入室しました"})
	return nil
}

func (r *Room) Post(from Member, text string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.members[from]; !ok {
		return
	}
	r.broadcast(Message{Type: MessageTypeMsg, Name: from.Name(), Text: text})
}

func (r *Room) Leave(m Member) (empty bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.members[m]; !ok {
		return false
	}
	delete(r.members, m)
	r.broadcast(Message{Type: MessageTypeSystem, Text: m.Name() + "が退室しました"})
	return len(r.members) == 0
}

func (r *Room) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
}

func (r *Room) broadcast(msg Message) {
	for m := range r.members {
		m.Deliver(msg)
	}
}
