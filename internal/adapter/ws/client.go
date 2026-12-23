package ws

import (
	"context"
	"errors"
	"io"
	"net"

	"github.com/coder/websocket"

	"github.com/maooz4426/agones-chat/internal/domain/room"
)

type Client struct {
	ws *websocket.Conn
}

func Dial(ctx context.Context, url, name string) (*Client, error) {
	wc, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		return nil, err
	}
	c := &Client{ws: wc}
	if err := c.write(room.Message{Type: room.TypeJoin, Name: name}); err != nil {
		_ = wc.CloseNow()
		return nil, err
	}
	return c, nil
}

func (c *Client) Send(text string) error {
	return c.write(room.Message{Type: room.TypeMsg, Text: text})
}

// Recv は相手が接続を閉じた場合に io.EOF を返す。
func (c *Client) Recv() (room.Message, error) {
	for {
		typ, data, err := c.ws.Read(context.Background())
		if err != nil {
			if isClosed(err) {
				return room.Message{}, io.EOF
			}
			return room.Message{}, err
		}
		if typ != websocket.MessageText {
			continue
		}
		if msg, ok := decode(data); ok {
			return msg, nil
		}
	}
}

func (c *Client) Close() error {
	return c.ws.Close(websocket.StatusNormalClosure, "")
}

func (c *Client) write(msg room.Message) error {
	b, err := encode(msg)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	return c.ws.Write(ctx, websocket.MessageText, b)
}

func isClosed(err error) bool {
	return websocket.CloseStatus(err) != -1 || errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed)
}
