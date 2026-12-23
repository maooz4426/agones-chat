package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/maooz4426/agones-chat/internal/domain/allocator"
	"github.com/maooz4426/agones-chat/internal/domain/room"
)

type Client struct {
	baseURL string
	hc      *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		hc:      &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *Client) CreateRoom(ctx context.Context) (RoomInfo, error) {
	return c.do(ctx, http.MethodPost, "/rooms", http.StatusCreated)
}

// GetRoom はルームがない場合に allocator.ErrNotFound を返す。
func (c *Client) GetRoom(ctx context.Context, id room.ID) (RoomInfo, error) {
	return c.do(ctx, http.MethodGet, "/rooms/"+url.PathEscape(string(id)), http.StatusOK)
}

func (c *Client) do(ctx context.Context, method, path string, wantStatus int) (RoomInfo, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, nil)
	if err != nil {
		return RoomInfo{}, err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return RoomInfo{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return RoomInfo{}, allocator.ErrNotFound
	}
	if resp.StatusCode != wantStatus {
		var e errorResponse
		_ = json.NewDecoder(resp.Body).Decode(&e)
		return RoomInfo{}, fmt.Errorf("%s %s: status %d: %s", method, path, resp.StatusCode, e.Error)
	}
	var info RoomInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return RoomInfo{}, fmt.Errorf("decode response: %w", err)
	}
	return info, nil
}
