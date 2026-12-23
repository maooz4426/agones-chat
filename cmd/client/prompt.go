package main

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"sync"
)

const promptText = "> "

const (
	keyCtrlC     = 0x03
	keyCtrlD     = 0x04
	keyBackspace = 0x08
	keyLF        = '\n'
	keyCR        = '\r'
	keyCtrlU     = 0x15
	keyEsc       = 0x1b
	keyDelete    = 0x7f
)

// prompt は raw モードの端末で、最下行に入力中の行を表示し続ける。
// 描き直すときは行全体を消して書き直す。カーソルを横に動かさないので、日本語のような全角文字でも表示がずれない。
// ただし、端末の幅を超えて折り返した行は、きれいに消せない。
type prompt struct {
	mu   sync.Mutex
	out  io.Writer
	line []rune
}

func newPrompt(out io.Writer) *prompt {
	p := &prompt{out: out}
	p.mu.Lock()
	p.redraw()
	p.mu.Unlock()
	return p
}

// Println は入力中の行の上に1行を出す。受信用の goroutine から呼ばれる。
func (p *prompt) Println(s string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fmt.Fprintf(p.out, "\r\x1b[2K%s\r\n", s)
	p.redraw()
}

func (p *prompt) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	fmt.Fprint(p.out, "\r\x1b[2K")
}

// Run はキー入力を読み、Enter のたびに onLine を呼ぶ。Ctrl-C か、空の行での Ctrl-D で nil を返す。
func (p *prompt) Run(in io.Reader, onLine func(string) error) error {
	r := bufio.NewReader(in)
	for {
		key, _, err := r.ReadRune()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}

		switch {
		case key == keyCtrlC:
			return nil
		case key == keyCtrlD:
			if p.isEmpty() {
				return nil
			}
		case key == keyCR || key == keyLF:
			text := p.take()
			if strings.TrimSpace(text) == "" {
				continue
			}
			if err := onLine(text); err != nil {
				return err
			}
		case key == keyBackspace || key == keyDelete:
			p.edit(func(line []rune) []rune {
				if len(line) == 0 {
					return line
				}
				return line[:len(line)-1]
			})
		case key == keyCtrlU:
			p.edit(func([]rune) []rune { return nil })
		case key == keyEsc:
			skipEscapeSequence(r)
		case key < 0x20:
		default:
			p.edit(func(line []rune) []rune { return append(line, key) })
		}
	}
}

func (p *prompt) isEmpty() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.line) == 0
}

func (p *prompt) take() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	text := string(p.line)
	p.line = nil
	p.redraw()
	return text
}

func (p *prompt) edit(f func([]rune) []rune) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.line = f(p.line)
	p.redraw()
}

func (p *prompt) redraw() {
	fmt.Fprintf(p.out, "\r\x1b[2K%s%s", promptText, string(p.line))
}

// skipEscapeSequence は矢印キーなどのエスケープシーケンスを読み捨てる。行の編集は末尾への追加と削除だけにしているため。
func skipEscapeSequence(r *bufio.Reader) {
	next, _, err := r.ReadRune()
	if err != nil || (next != '[' && next != 'O') {
		return
	}
	for {
		b, err := r.ReadByte()
		if err != nil || (b >= 0x40 && b <= 0x7e) {
			return
		}
	}
}
