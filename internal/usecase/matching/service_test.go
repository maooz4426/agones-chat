package matching

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/maooz4426/agones-chat/internal/domain/allocator"
	"github.com/maooz4426/agones-chat/internal/domain/room"
)

type fakeAllocator struct {
	allocated []room.ID
	err       error
}

var _ allocator.Allocator = (*fakeAllocator)(nil)

func (f *fakeAllocator) Allocate(_ context.Context, id room.ID) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	f.allocated = append(f.allocated, id)
	return "127.0.0.1:7000", nil
}

func (f *fakeAllocator) Lookup(_ context.Context, id room.ID) (string, error) {
	if slices.Contains(f.allocated, id) {
		return "127.0.0.1:7000", nil
	}
	return "", allocator.ErrNotFound
}

var errNoCapacity = errors.New("no capacity")

func TestServiceCreate(t *testing.T) {
	tests := []struct {
		name     string
		allocErr error
		wantAddr string
		wantErr  error
	}{
		{name: "正常: 新しい ID を Allocator に渡し、アドレスを返す", wantAddr: "127.0.0.1:7000"},
		{name: "異常: Allocator のエラーを返す", allocErr: errNoCapacity, wantErr: errNoCapacity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fa := &fakeAllocator{err: tt.allocErr}
			s := New(fa)

			id, addr, err := s.Create(t.Context())

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			if !slices.Equal(fa.allocated, []room.ID{id}) {
				t.Errorf("allocated %v, want [%s]", fa.allocated, id)
			}
			if addr != tt.wantAddr {
				t.Errorf("addr = %q, want %q", addr, tt.wantAddr)
			}
		})
	}
}

func TestServiceFind(t *testing.T) {
	tests := []struct {
		name     string
		allocate bool
		wantAddr string
		wantErr  error
	}{
		{name: "正常: 作成したルームのアドレスを返す", allocate: true, wantAddr: "127.0.0.1:7000"},
		{name: "異常: 存在しないルームは ErrNotFound を返す", allocate: false, wantErr: allocator.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := New(&fakeAllocator{})
			id := room.ID("unknown")
			if tt.allocate {
				var err error
				if id, _, err = s.Create(t.Context()); err != nil {
					t.Fatal(err)
				}
			}

			addr, err := s.Find(t.Context(), id)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if addr != tt.wantAddr {
				t.Errorf("addr = %q, want %q", addr, tt.wantAddr)
			}
		})
	}
}
