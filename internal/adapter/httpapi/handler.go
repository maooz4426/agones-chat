package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/maooz4426/agones-chat/internal/domain/allocator"
	"github.com/maooz4426/agones-chat/internal/domain/room"
	"github.com/maooz4426/agones-chat/internal/usecase/matching"
)

type RoomInfo struct {
	RoomID room.ID `json:"room_id"`
	Addr   string  `json:"addr"`
	URL    string  `json:"url"`
}

type errorResponse struct {
	Error string `json:"error"`
}

type handler struct {
	svc     *matching.Service
	logger  *slog.Logger
	roomURL func(addr string) string
}

// NewHandler の roomURL は、ルームのアドレスからクライアントが接続する URL を作る。
// adapter 同士の依存を避けるため、ルームとの通信方式（ws）は cmd から渡す。
func NewHandler(svc *matching.Service, logger *slog.Logger, roomURL func(addr string) string) http.Handler {
	h := &handler{svc: svc, logger: logger, roomURL: roomURL}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /rooms", h.createRoom)
	mux.HandleFunc("GET /rooms/{id}", h.getRoom)
	return mux
}

func (h *handler) createRoom(w http.ResponseWriter, r *http.Request) {
	id, addr, err := h.svc.Create(r.Context())
	if err != nil {
		h.logger.Error("create room failed", "err", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "failed to create room"})
		return
	}
	writeJSON(w, http.StatusCreated, h.roomInfo(id, addr))
}

func (h *handler) getRoom(w http.ResponseWriter, r *http.Request) {
	id := room.ID(r.PathValue("id"))
	addr, err := h.svc.Find(r.Context(), id)
	switch {
	case errors.Is(err, allocator.ErrNotFound):
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "room not found"})
	case err != nil:
		h.logger.Error("find room failed", "room", id, "err", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "failed to find room"})
	default:
		writeJSON(w, http.StatusOK, h.roomInfo(id, addr))
	}
}

func (h *handler) roomInfo(id room.ID, addr string) RoomInfo {
	return RoomInfo{RoomID: id, Addr: addr, URL: h.roomURL(addr)}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
