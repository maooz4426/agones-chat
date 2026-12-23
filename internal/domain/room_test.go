package domain

import (
	"encoding/hex"
	"errors"
	"slices"
	"testing"
)

type fakeMember struct {
	name string
	got  []Message
}

var _ Member = (*fakeMember)(nil)

func (f *fakeMember) Name() string        { return f.name }
func (f *fakeMember) Deliver(msg Message) { f.got = append(f.got, msg) }

func system(text string) Message { return Message{Type: MessageTypeSystem, Text: text} }

// setupRoom は names の順に入室させ、入室時に届いたメッセージを消した状態で返す。
func setupRoom(t *testing.T, names ...string) (*Room, []*fakeMember) {
	t.Helper()
	r := NewRoom()
	members := make([]*fakeMember, len(names))
	for i, n := range names {
		members[i] = &fakeMember{name: n}
		if err := r.Join(members[i]); err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range members {
		m.got = nil
	}
	return r, members
}

func TestRoomJoin(t *testing.T) {
	tests := []struct {
		name         string
		existing     []string
		closed       bool
		wantErr      error
		wantExisting []Message
		wantJoiner   []Message
	}{
		{
			name:         "正常: 入室すると、入室した本人を含む全員に system メッセージを配る",
			existing:     []string{"taro"},
			wantExisting: []Message{system("hanakoが入室しました")},
			wantJoiner:   []Message{system("hanakoが入室しました")},
		},
		{
			name:       "正常: 最初の1人も自分の入室メッセージを受け取る",
			wantJoiner: []Message{system("hanakoが入室しました")},
		},
		{
			name:     "異常: Close の後は入室できない",
			existing: []string{"taro"},
			closed:   true,
			wantErr:  ErrRoomClosed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, members := setupRoom(t, tt.existing...)
			if tt.closed {
				r.Close()
			}
			joiner := &fakeMember{name: "hanako"}

			err := r.Join(joiner)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			for _, m := range members {
				if !slices.Equal(m.got, tt.wantExisting) {
					t.Errorf("%s got %v, want %v", m.name, m.got, tt.wantExisting)
				}
			}
			if !slices.Equal(joiner.got, tt.wantJoiner) {
				t.Errorf("joiner got %v, want %v", joiner.got, tt.wantJoiner)
			}
		})
	}
}

func TestRoomPost(t *testing.T) {
	chat := Message{Type: MessageTypeMsg, Name: "taro", Text: "こんにちは"}
	tests := []struct {
		name       string
		fromMember bool
		want       []Message
	}{
		{name: "正常: 送った本人を含む全員に配る", fromMember: true, want: []Message{chat}},
		{name: "異常: 参加していない人の発言は配らない", fromMember: false, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, members := setupRoom(t, "hanako")
			from := &fakeMember{name: "taro"}
			if tt.fromMember {
				if err := r.Join(from); err != nil {
					t.Fatal(err)
				}
				members = append(members, from)
				for _, m := range members {
					m.got = nil
				}
			}

			r.Post(from, "こんにちは")

			for _, m := range members {
				if !slices.Equal(m.got, tt.want) {
					t.Errorf("%s got %v, want %v", m.name, m.got, tt.want)
				}
			}
		})
	}
}

func TestRoomLeave(t *testing.T) {
	tests := []struct {
		name       string
		members    []string
		leaver     string
		wantEmpty  bool
		wantOthers []Message
	}{
		{
			name:       "正常: ほかの参加者が残る場合は空でなく、残った人に退室を配る",
			members:    []string{"taro", "hanako"},
			leaver:     "hanako",
			wantEmpty:  false,
			wantOthers: []Message{system("hanakoが退室しました")},
		},
		{
			name:      "正常: 最後の1人が抜けると空になる",
			members:   []string{"taro"},
			leaver:    "taro",
			wantEmpty: true,
		},
		{
			name:      "異常: 参加していない人が抜けても空にならず、だれにも配らない",
			members:   []string{"taro"},
			leaver:    "stranger",
			wantEmpty: false,
		},
		{
			name:      "異常: だれもいないルームで参加していない人が抜けても空にならない",
			leaver:    "stranger",
			wantEmpty: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, members := setupRoom(t, tt.members...)
			leaver := &fakeMember{name: tt.leaver}
			var others []*fakeMember
			for _, m := range members {
				if m.name == tt.leaver {
					leaver = m
					continue
				}
				others = append(others, m)
			}

			empty := r.Leave(leaver)

			if empty != tt.wantEmpty {
				t.Errorf("empty = %v, want %v", empty, tt.wantEmpty)
			}
			for _, m := range others {
				if !slices.Equal(m.got, tt.wantOthers) {
					t.Errorf("%s got %v, want %v", m.name, m.got, tt.wantOthers)
				}
			}
		})
	}
}

func TestNewRoomID(t *testing.T) {
	tests := []struct {
		name    string
		count   int
		wantLen int
	}{
		{name: "正常: 8桁の hex で、毎回ちがう値になる", count: 100, wantLen: 8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			seen := make(map[RoomID]bool)
			for range tt.count {
				id := NewRoomID()
				if len(id) != tt.wantLen {
					t.Fatalf("len(%q) = %d, want %d", id, len(id), tt.wantLen)
				}
				if _, err := hex.DecodeString(string(id)); err != nil {
					t.Fatalf("not hex: %q", id)
				}
				if seen[id] {
					t.Fatalf("duplicate ID: %q", id)
				}
				seen[id] = true
			}
		})
	}
}
