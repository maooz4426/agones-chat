package allocator

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"github.com/maooz4426/agones-chat/internal/domain/allocator"
	"github.com/maooz4426/agones-chat/internal/domain/room"
)

const (
	readyTimeout  = 5 * time.Second
	probeInterval = 100 * time.Millisecond
)

// Local はルームごとにサーバーのバイナリを子プロセスとして起動する。
type Local struct {
	serverBin string
	logger    *slog.Logger

	mu    sync.Mutex
	rooms map[room.ID]string
}

var _ allocator.Allocator = (*Local)(nil)

func NewLocal(serverBin string, logger *slog.Logger) *Local {
	return &Local{serverBin: serverBin, logger: logger, rooms: make(map[room.ID]string)}
}

func (l *Local) Allocate(ctx context.Context, id room.ID) (string, error) {
	port, err := freePort()
	if err != nil {
		return "", fmt.Errorf("find free port: %w", err)
	}
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))

	out := &prefixWriter{prefix: fmt.Sprintf("[room %s] ", id), w: os.Stderr}
	cmd := exec.Command(l.serverBin, "-port", strconv.Itoa(port))
	cmd.Stdout = out
	cmd.Stderr = out
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("start server: %w", err)
	}

	// 子プロセスが Ready になる前に終了した場合でも一覧に残らないよう、Wait より前に登録する。
	l.mu.Lock()
	l.rooms[id] = addr
	l.mu.Unlock()

	exited := make(chan struct{})
	go func() {
		err := cmd.Wait()
		l.mu.Lock()
		delete(l.rooms, id)
		l.mu.Unlock()
		l.logger.Info("room process exited", "room", id, "err", err)
		close(exited)
	}()

	if err := waitReady(ctx, addr, exited); err != nil {
		_ = cmd.Process.Kill()
		return "", err
	}
	l.logger.Info("room allocated", "room", id, "addr", addr)
	return addr, nil
}

func (l *Local) Lookup(_ context.Context, id room.ID) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	addr, ok := l.rooms[id]
	if !ok {
		return "", allocator.ErrNotFound
	}
	return addr, nil
}

// freePort は空いているポートを返す。閉じてから子プロセスが Listen するまでの間に、
// 別のプロセスに取られることがある。学習用なので許容し、その場合は waitReady が失敗する。
func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// waitReady は TCP で接続できるまで待つ。サーバーは Listen の直後に Ready を呼ぶので、接続できれば Ready とみなす。
// 確認用の接続は1行も送らずに閉じるので、サーバーは参加者として数えない。
func waitReady(ctx context.Context, addr string, exited <-chan struct{}) error {
	ctx, cancel := context.WithTimeout(ctx, readyTimeout)
	defer cancel()
	t := time.NewTicker(probeInterval)
	defer t.Stop()
	for {
		d := net.Dialer{Timeout: probeInterval}
		if c, err := d.DialContext(ctx, "tcp", addr); err == nil {
			_ = c.Close()
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("server at %s not ready: %w", addr, ctx.Err())
		case <-exited:
			return errors.New("server exited before ready")
		case <-t.C:
		}
	}
}

type prefixWriter struct {
	prefix string
	w      io.Writer
	buf    []byte
}

func (p *prefixWriter) Write(b []byte) (int, error) {
	p.buf = append(p.buf, b...)
	for {
		i := bytes.IndexByte(p.buf, '\n')
		if i < 0 {
			return len(b), nil
		}
		if _, err := fmt.Fprintf(p.w, "%s%s\n", p.prefix, p.buf[:i]); err != nil {
			return 0, err
		}
		p.buf = p.buf[i+1:]
	}
}
