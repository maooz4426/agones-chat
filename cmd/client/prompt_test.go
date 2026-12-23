package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

func TestPromptRun(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantLines []string
	}{
		{name: "正常: Enter ごとに1行を送る", input: "a\rこんにちは\r", wantLines: []string{"a", "こんにちは"}},
		{name: "正常: LF でも送る", input: "a\n", wantLines: []string{"a"}},
		{name: "正常: Backspace で末尾の1文字を消す", input: "abc\x7fd\r", wantLines: []string{"abd"}},
		{name: "正常: 全角文字も1文字ずつ消す", input: "こんにちは\x7f\x7f\r", wantLines: []string{"こんに"}},
		{name: "正常: Ctrl-U で行全体を消す", input: "xyz\x15ok\r", wantLines: []string{"ok"}},
		{name: "正常: 矢印キーのエスケープシーケンスは無視する", input: "\x1b[Ahi\r", wantLines: []string{"hi"}},
		{name: "正常: 空白だけの行は送らない", input: "   \r", wantLines: nil},
		{name: "正常: Ctrl-C で入力中の行を送らずに終わる", input: "a\x03b\r", wantLines: nil},
		{name: "正常: 入力中の Ctrl-D は無視する", input: "a\x04\r", wantLines: []string{"a"}},
		{name: "正常: 空の行での Ctrl-D で終わる", input: "a\r\x04b\r", wantLines: []string{"a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var lines []string
			p := newPrompt(&bytes.Buffer{})
			err := p.Run(strings.NewReader(tt.input), func(s string) error {
				lines = append(lines, s)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(lines, tt.wantLines) {
				t.Errorf("lines = %q, want %q", lines, tt.wantLines)
			}
		})
	}
}

func TestPromptOutput(t *testing.T) {
	tests := []struct {
		name    string
		typed   string
		action  func(p *prompt)
		wantOut string
	}{
		{
			name:    "正常: Enter の後は入力欄が空のプロンプトだけになる",
			typed:   "a",
			action:  func(p *prompt) { p.take() },
			wantOut: "\r\x1b[2K> ",
		},
		{
			name:    "正常: 受信した行を入力中の行の上に出し、入力中の行を描き直す",
			typed:   "a",
			action:  func(p *prompt) { p.Println("[hanako] a") },
			wantOut: "\r\x1b[2K[hanako] a\r\n\r\x1b[2K> a",
		},
		{
			name:    "正常: Close でプロンプトの行を消す",
			typed:   "a",
			action:  func(p *prompt) { p.Close() },
			wantOut: "\r\x1b[2K",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			p := newPrompt(&buf)
			p.edit(func([]rune) []rune { return []rune(tt.typed) })
			buf.Reset()

			tt.action(p)

			if buf.String() != tt.wantOut {
				t.Errorf("got %q, want %q", buf.String(), tt.wantOut)
			}
		})
	}
}
