package ws

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/maooz4426/agones-chat/internal/domain"
)

type wireMessage struct {
	Type string `json:"type"`
	Name string `json:"name,omitempty"`
	Text string `json:"text,omitempty"`
}

func encode(msg domain.Message) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(wireMessage{Type: string(msg.Type), Name: msg.Name, Text: msg.Text}); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func decode(data []byte) (domain.Message, bool) {
	var w wireMessage
	if err := json.Unmarshal(data, &w); err != nil || w.Type == "" {
		return domain.Message{}, false
	}
	return domain.Message{Type: domain.MessageType(w.Type), Name: w.Name, Text: w.Text}, true
}

// chatText はメッセージから発言の本文を取り出す。wscat から使えるよう、JSON として読めないメッセージはそのまま本文にする。
func chatText(data []byte) (string, bool) {
	if msg, ok := decode(data); ok {
		return msg.Text, msg.Type == domain.MessageTypeMsg && msg.Text != ""
	}
	text := strings.TrimRight(string(data), "\r\n")
	return text, strings.TrimSpace(text) != ""
}
