package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/maooz4426/agones-chat/internal/domain/allocator"
	"github.com/maooz4426/agones-chat/internal/domain/room"
	"github.com/maooz4426/agones-chat/internal/usecase/matching"
)

type fakeAllocator struct {
	mu    sync.Mutex
	rooms map[room.ID]string
	err   error
}

var _ allocator.Allocator = (*fakeAllocator)(nil)

func (f *fakeAllocator) Allocate(_ context.Context, id room.ID) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rooms[id] = "127.0.0.1:7000"
	return f.rooms[id], nil
}

func (f *fakeAllocator) Lookup(_ context.Context, id room.ID) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	addr, ok := f.rooms[id]
	if !ok {
		return "", allocator.ErrNotFound
	}
	return addr, nil
}

func newHandler(allocErr error) http.Handler {
	fa := &fakeAllocator{rooms: make(map[room.ID]string), err: allocErr}
	return NewHandler(matching.New(fa), slog.New(slog.DiscardHandler), func(addr string) string { return "ws://" + addr + "/ws" })
}

func serve(h http.Handler, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

const createdPlaceholder = "{created}"

func TestHandler(t *testing.T) {
	tests := []struct {
		name        string
		allocErr    error
		createFirst bool
		method      string
		path        string
		wantStatus  int
		wantRoom    bool
	}{
		{
			name:       "正常: POST /rooms は 201 と room_id・addr を返す",
			method:     http.MethodPost,
			path:       "/rooms",
			wantStatus: http.StatusCreated,
			wantRoom:   true,
		},
		{
			name:        "正常: GET /rooms/{id} は作成したルームで 200 を返す",
			createFirst: true,
			method:      http.MethodGet,
			path:        "/rooms/" + createdPlaceholder,
			wantStatus:  http.StatusOK,
			wantRoom:    true,
		},
		{
			name:       "異常: Allocate が失敗すると POST /rooms は 500 を返す",
			allocErr:   errors.New("boom"),
			method:     http.MethodPost,
			path:       "/rooms",
			wantStatus: http.StatusInternalServerError,
		},
		{
			name:       "異常: GET /rooms/{id} は存在しないルームで 404 を返す",
			method:     http.MethodGet,
			path:       "/rooms/unknown",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "異常: 対応していないメソッドは 405 を返す",
			method:     http.MethodDelete,
			path:       "/rooms/unknown",
			wantStatus: http.StatusMethodNotAllowed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHandler(tt.allocErr)
			var created RoomInfo
			if tt.createFirst {
				if err := json.NewDecoder(serve(h, http.MethodPost, "/rooms").Body).Decode(&created); err != nil {
					t.Fatal(err)
				}
			}
			path := strings.Replace(tt.path, createdPlaceholder, string(created.RoomID), 1)

			rec := serve(h, tt.method, path)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if !tt.wantRoom {
				return
			}
			var got RoomInfo
			if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
				t.Fatal(err)
			}
			if got.RoomID == "" || got.Addr != "127.0.0.1:7000" || got.URL != "ws://127.0.0.1:7000/ws" {
				t.Errorf("got %+v", got)
			}
			if tt.createFirst && got != created {
				t.Errorf("got %+v, want %+v", got, created)
			}
		})
	}
}

func TestClient(t *testing.T) {
	tests := []struct {
		name          string
		allocErr      error
		lookupID      room.ID
		wantCreateErr bool
		wantGetErr    error
	}{
		{name: "正常: CreateRoom で作ったルームを GetRoom で取得できる"},
		{name: "異常: 存在しないルームの GetRoom は ErrNotFound を返す", lookupID: "unknown", wantGetErr: allocator.ErrNotFound},
		{name: "異常: API が 500 を返すと CreateRoom はエラーを返す", allocErr: errors.New("boom"), wantCreateErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(newHandler(tt.allocErr))
			defer srv.Close()
			c := NewClient(srv.URL)

			created, err := c.CreateRoom(t.Context())
			if (err != nil) != tt.wantCreateErr {
				t.Fatalf("CreateRoom err = %v, want error: %v", err, tt.wantCreateErr)
			}
			if tt.wantCreateErr {
				return
			}

			id := tt.lookupID
			if id == "" {
				id = created.RoomID
			}
			got, err := c.GetRoom(t.Context(), id)

			if !errors.Is(err, tt.wantGetErr) {
				t.Fatalf("GetRoom err = %v, want %v", err, tt.wantGetErr)
			}
			if tt.wantGetErr == nil && got != created {
				t.Errorf("got %+v, want %+v", got, created)
			}
		})
	}
}
