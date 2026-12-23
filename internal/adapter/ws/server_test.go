package ws

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/maooz4426/agones-chat/internal/domain"
	"github.com/maooz4426/agones-chat/internal/usecase"
)

type nopLifecycle struct{}

var _ domain.Lifecycle = nopLifecycle{}

func (nopLifecycle) Ready() error    { return nil }
func (nopLifecycle) Health() error   { return nil }
func (nopLifecycle) Shutdown() error { return nil }

// Allocated は nil を返し、無人タイマーを動かさない。
func (nopLifecycle) Allocated() <-chan struct{} { return nil }

type server struct {
	addr  string
	svc   *usecase.ChatroomService
	errCh chan error
}

func startServer(t *testing.T) *server {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	svc := usecase.NewChatroomService(nopLifecycle{}, usecase.ChatroomConfig{IdleTimeout: time.Minute, HealthInterval: time.Hour})
	if err := svc.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	s := &server{addr: ln.Addr().String(), svc: svc, errCh: make(chan error, 1)}
	go func() { s.errCh <- Serve(ln, svc) }()
	t.Cleanup(func() { _ = ln.Close() })
	return s
}

func dial(t *testing.T, addr, name string) *Client {
	t.Helper()
	c, err := Dial(t.Context(), URL(addr), name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.ws.CloseNow() })
	return c
}

// dialRaw は join を送らない、素の WebSocket 接続を作る（wscat 相当）。
func dialRaw(t *testing.T, addr string) *websocket.Conn {
	t.Helper()
	wc, _, err := websocket.Dial(t.Context(), URL(addr), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = wc.CloseNow() })
	return wc
}

func writeRaw(t *testing.T, wc *websocket.Conn, typ websocket.MessageType, data string) {
	t.Helper()
	if err := wc.Write(t.Context(), typ, []byte(data)); err != nil {
		t.Fatal(err)
	}
}

func readRaw(t *testing.T, wc *websocket.Conn) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	_, data, err := wc.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return string(data)
}

func expect(t *testing.T, c *Client, want domain.Message) {
	t.Helper()
	type result struct {
		msg domain.Message
		err error
	}
	ch := make(chan result, 1)
	go func() {
		msg, err := c.Recv()
		ch <- result{msg, err}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			t.Fatalf("recv: %v", r.err)
		}
		if r.msg != want {
			t.Fatalf("got %+v, want %+v", r.msg, want)
		}
	case <-time.After(time.Second):
		t.Fatalf("timeout waiting for %+v", want)
	}
}

func assertNotDone(t *testing.T, s *server) {
	t.Helper()
	select {
	case <-s.svc.Done():
		t.Fatal("service shut down unexpectedly")
	case <-time.After(50 * time.Millisecond):
	}
}

func system(text string) domain.Message {
	return domain.Message{Type: domain.MessageTypeSystem, Text: text}
}

func TestServeChat(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T, addr string)
	}{
		{
			name: "正常: JSON のクライアント同士で会話でき、退室が通知される",
			run: func(t *testing.T, addr string) {
				a := dial(t, addr, "taro")
				expect(t, a, system("taroが入室しました"))
				b := dial(t, addr, "hanako")
				expect(t, a, system("hanakoが入室しました"))
				expect(t, b, system("hanakoが入室しました"))

				if err := a.Send("こんにちは"); err != nil {
					t.Fatal(err)
				}
				want := domain.Message{Type: domain.MessageTypeMsg, Name: "taro", Text: "こんにちは"}
				expect(t, a, want)
				expect(t, b, want)

				_ = b.Close()
				expect(t, a, system("hanakoが退室しました"))
			},
		},
		{
			name: "正常: JSON でないテキストメッセージのクライアントは guest-N で入室し、最初のメッセージから発言になる",
			run: func(t *testing.T, addr string) {
				a := dial(t, addr, "taro")
				expect(t, a, system("taroが入室しました"))

				raw := dialRaw(t, addr)
				writeRaw(t, raw, websocket.MessageText, "hello <wscat>")

				expect(t, a, system("guest-1が入室しました"))
				expect(t, a, domain.Message{Type: domain.MessageTypeMsg, Name: "guest-1", Text: "hello <wscat>"})

				if got, want := readRaw(t, raw), `{"type":"system","text":"guest-1が入室しました"}`; got != want {
					t.Errorf("raw got %q, want %q", got, want)
				}
				if got, want := readRaw(t, raw), `{"type":"msg","name":"guest-1","text":"hello <wscat>"}`; got != want {
					t.Errorf("raw got %q, want %q", got, want)
				}
			},
		},
		{
			name: "正常: バイナリメッセージは無視する",
			run: func(t *testing.T, addr string) {
				a := dial(t, addr, "taro")
				expect(t, a, system("taroが入室しました"))

				raw := dialRaw(t, addr)
				writeRaw(t, raw, websocket.MessageText, `{"type":"join","name":"hanako"}`)
				writeRaw(t, raw, websocket.MessageBinary, "binary")
				writeRaw(t, raw, websocket.MessageText, `{"type":"msg","text":"text"}`)

				expect(t, a, system("hanakoが入室しました"))
				expect(t, a, domain.Message{Type: domain.MessageTypeMsg, Name: "hanako", Text: "text"})
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := startServer(t)
			tt.run(t, s.addr)
		})
	}
}

func TestServeShutdown(t *testing.T) {
	tests := []struct {
		name     string
		connect  func(t *testing.T, addr string)
		wantDone bool
	}{
		{
			name: "正常: 最後の1人が抜けると Serve が nil を返す",
			connect: func(t *testing.T, addr string) {
				raw := dialRaw(t, addr)
				writeRaw(t, raw, websocket.MessageText, `{"type":"join","name":"taro"}`)
				_ = readRaw(t, raw)
				_ = raw.Close(websocket.StatusNormalClosure, "")
			},
			wantDone: true,
		},
		{
			name: "正常: ハンドシェイクをせずに閉じた TCP 接続は入室とみなさず、終了しない",
			connect: func(t *testing.T, addr string) {
				nc, err := net.Dial("tcp", addr)
				if err != nil {
					t.Fatal(err)
				}
				_ = nc.Close()
			},
			wantDone: false,
		},
		{
			name: "正常: ハンドシェイクの後に1つもメッセージを送らずに閉じた接続は入室とみなさない",
			connect: func(t *testing.T, addr string) {
				raw := dialRaw(t, addr)
				_ = raw.Close(websocket.StatusNormalClosure, "")
			},
			wantDone: false,
		},
		{
			name: "異常: WebSocket でない HTTP リクエストは 426 で拒否し、入室しない",
			connect: func(t *testing.T, addr string) {
				resp, err := http.Get("http://" + addr + Path)
				if err != nil {
					t.Fatal(err)
				}
				_ = resp.Body.Close()
				if resp.StatusCode != http.StatusUpgradeRequired {
					t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusUpgradeRequired)
				}
			},
			wantDone: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := startServer(t)

			tt.connect(t, s.addr)

			if !tt.wantDone {
				assertNotDone(t, s)
				return
			}
			select {
			case err := <-s.errCh:
				if err != nil {
					t.Errorf("Serve returned %v, want nil", err)
				}
			case <-time.After(time.Second):
				t.Fatal("Serve did not return")
			}
		})
	}
}

func TestClientRecv(t *testing.T) {
	tests := []struct {
		name      string
		closeCode websocket.StatusCode
		wantEOF   bool
	}{
		{name: "正常: サーバーが正常に接続を閉じると io.EOF を返す", closeCode: websocket.StatusNormalClosure, wantEOF: true},
		{name: "正常: サーバーが GoingAway で接続を閉じても io.EOF を返す", closeCode: websocket.StatusGoingAway, wantEOF: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				wc, err := websocket.Accept(w, r, nil)
				if err != nil {
					return
				}
				_, _, _ = wc.Read(context.Background())
				_ = wc.Close(tt.closeCode, "")
			}))
			defer srv.Close()

			c, err := Dial(t.Context(), "ws://"+strings.TrimPrefix(srv.URL, "http://"), "taro")
			if err != nil {
				t.Fatal(err)
			}
			defer c.ws.CloseNow()

			_, err = c.Recv()

			if got := errors.Is(err, io.EOF); got != tt.wantEOF {
				t.Errorf("err = %v, want io.EOF: %v", err, tt.wantEOF)
			}
		})
	}
}
