package ws

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/maooz4426/agones-chat/internal/domain"
	"github.com/maooz4426/agones-chat/internal/usecase"
)

const (
	Path = "/ws"

	sendBuffer   = 32
	writeTimeout = 5 * time.Second
	pingInterval = 20 * time.Second
	pingTimeout  = 5 * time.Second
)

func URL(addr string) string {
	return "ws://" + addr + Path
}

// Serve は svc が終了すると、ln と全接続を閉じて nil を返す。
func Serve(ln net.Listener, svc *usecase.ChatroomService) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	h := &handler{ctx: ctx, svc: svc}
	mux := http.NewServeMux()
	mux.Handle("GET "+Path, h)
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}

	go func() {
		<-svc.Done()
		// http.Server.Close は Hijack 済みの WebSocket 接続を閉じないので、ctx で各接続を止める。
		cancel()
		_ = srv.Close()
	}()

	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

type handler struct {
	ctx    context.Context
	svc    *usecase.ChatroomService
	guests atomic.Int64
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	wc, err := websocket.Accept(w, r, nil)
	if err != nil {
		slog.Debug("websocket accept failed", "remote", r.RemoteAddr, "err", err)
		return
	}
	// Accept の後は r.Context() を使わない（Hijack 済みのため）。
	h.handle(wc, r.RemoteAddr)
}

type conn struct {
	ws     *websocket.Conn
	name   string
	send   chan domain.Message
	cancel context.CancelFunc
}

var _ domain.Member = (*conn)(nil)

func (c *conn) Name() string { return c.name }

func (c *conn) Deliver(msg domain.Message) {
	select {
	case c.send <- msg:
	default:
		// 遅いクライアントのせいでルーム全体の配信が止まらないよう、送信が詰まった接続は切る。
		c.cancel()
	}
}

func (c *conn) writeLoop(ctx context.Context) {
	for msg := range c.send {
		b, err := encode(msg)
		if err != nil {
			continue
		}
		wctx, cancel := context.WithTimeout(ctx, writeTimeout)
		err = c.ws.Write(wctx, websocket.MessageText, b)
		cancel()
		if err != nil {
			c.cancel()
		}
	}
}

// pingLoop は応答のない接続を切る。Ping は Read と並行して呼ぶ必要があるので、読み取りのループとは別の goroutine で動かす。
func (c *conn) pingLoop(ctx context.Context) {
	t := time.NewTicker(pingInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			pctx, cancel := context.WithTimeout(ctx, pingTimeout)
			err := c.ws.Ping(pctx)
			cancel()
			if err != nil {
				c.cancel()
				return
			}
		}
	}
}

func (h *handler) handle(wc *websocket.Conn, remote string) {
	ctx, cancel := context.WithCancel(h.ctx)
	defer cancel()
	defer wc.CloseNow()

	first, err := readText(ctx, wc)
	if err != nil {
		return
	}

	var name string
	if msg, ok := decode(first); ok && msg.Type == domain.MessageTypeJoin {
		name = msg.Name
	}
	firstText, hasFirstText := "", false
	if name == "" {
		name = fmt.Sprintf("guest-%d", h.guests.Add(1))
		firstText, hasFirstText = chatText(first)
	}

	c := &conn{ws: wc, name: name, send: make(chan domain.Message, sendBuffer), cancel: cancel}
	go c.writeLoop(ctx)
	if err := h.svc.Join(c); err != nil {
		close(c.send)
		return
	}
	slog.Info("joined", "name", name, "remote", remote)
	defer func() {
		h.svc.Leave(c)
		// Leave の後は Deliver が呼ばれないので、ここで閉じてよい。
		close(c.send)
		slog.Info("left", "name", name)
	}()
	go c.pingLoop(ctx)

	if hasFirstText {
		h.svc.Post(c, firstText)
	}
	for {
		data, err := readText(ctx, wc)
		if err != nil {
			return
		}
		if text, ok := chatText(data); ok {
			h.svc.Post(c, text)
		}
	}
}

func readText(ctx context.Context, wc *websocket.Conn) ([]byte, error) {
	for {
		typ, data, err := wc.Read(ctx)
		if err != nil {
			return nil, err
		}
		if typ == websocket.MessageText {
			return data, nil
		}
	}
}
