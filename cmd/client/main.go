package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/maooz4426/agones-chat/internal/adapter/httpapi"
	"github.com/maooz4426/agones-chat/internal/adapter/ws"
	"github.com/maooz4426/agones-chat/internal/domain"
	"golang.org/x/term"
)

const usage = `usage:
  chat create --name <name> [--api <url>]
  chat join <room_id> --name <name> [--api <url>]
  chat connect <addr|ws-url> --name <name>

The API URL comes from --api, then CHAT_API, then http://127.0.0.1:8080.`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}

	var err error
	switch os.Args[1] {
	case "create":
		err = runCreate(os.Args[2:])
	case "join":
		err = runJoin(os.Args[2:])
	case "connect":
		err = runConnect(os.Args[2:])
	case "help", "-h", "--help":
		fmt.Println(usage)
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func runCreate(args []string) error {
	fs := flag.NewFlagSet("create", flag.ExitOnError)
	name := fs.String("name", "", "display name")
	api := fs.String("api", defaultAPI(), "matching API URL")
	_ = fs.Parse(args)
	if *name == "" {
		return errors.New("--name is required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	info, err := httpapi.NewClient(*api).CreateRoom(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("room created: %s (%s)\n", info.RoomID, info.URL)
	return chat(info.URL, *name)
}

func runJoin(args []string) error {
	fs := flag.NewFlagSet("join", flag.ExitOnError)
	name := fs.String("name", "", "display name")
	api := fs.String("api", defaultAPI(), "matching API URL")
	id, err := parseWithPositional(fs, args, "room_id")
	if err != nil {
		return err
	}
	if *name == "" {
		return errors.New("--name is required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	info, err := httpapi.NewClient(*api).GetRoom(ctx, domain.RoomID(id))
	if err != nil {
		return fmt.Errorf("room %s: %w", id, err)
	}
	fmt.Printf("joining room %s (%s)\n", info.RoomID, info.URL)
	return chat(info.URL, *name)
}

func runConnect(args []string) error {
	fs := flag.NewFlagSet("connect", flag.ExitOnError)
	name := fs.String("name", "", "display name")
	target, err := parseWithPositional(fs, args, "addr|ws-url")
	if err != nil {
		return err
	}
	if *name == "" {
		return errors.New("--name is required")
	}
	return chat(roomURL(target), *name)
}

// parseWithPositional は位置引数をフラグの前でも後でも受け付ける。flag は最初の位置引数で解析を止めるため。
func parseWithPositional(fs *flag.FlagSet, args []string, label string) (string, error) {
	var pos string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		pos = args[0]
		_ = fs.Parse(args[1:])
	} else {
		_ = fs.Parse(args)
		pos = fs.Arg(0)
	}
	if pos == "" {
		return "", fmt.Errorf("<%s> is required", label)
	}
	return pos, nil
}

func defaultAPI() string {
	if v := os.Getenv("CHAT_API"); v != "" {
		return v
	}
	return "http://127.0.0.1:8080"
}

func roomURL(target string) string {
	if strings.HasPrefix(target, "ws://") || strings.HasPrefix(target, "wss://") {
		return target
	}
	return ws.URL(target)
}

func chat(url, name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	c, err := ws.Dial(ctx, url, name)
	cancel()
	if err != nil {
		return err
	}
	defer c.Close()

	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		err = chatInTerminal(c, fd)
	} else {
		err = chatWithPipe(c)
	}
	if errors.Is(err, io.EOF) {
		fmt.Println("disconnected")
		return nil
	}
	return err
}

func chatInTerminal(c *ws.Client, fd int) error {
	state, err := term.MakeRaw(fd)
	if err != nil {
		return err
	}
	defer term.Restore(fd, state)

	p := newPrompt(os.Stdout)
	defer p.Close()

	done := make(chan error, 2)
	go func() {
		for {
			msg, err := c.Recv()
			if err != nil {
				done <- err
				return
			}
			if s, ok := formatMessage(msg); ok {
				p.Println(s)
			}
		}
	}()
	go func() { done <- p.Run(os.Stdin, c.Send) }()
	return <-done
}

func chatWithPipe(c *ws.Client) error {
	done := make(chan error, 2)
	go func() {
		for {
			msg, err := c.Recv()
			if err != nil {
				done <- err
				return
			}
			if s, ok := formatMessage(msg); ok {
				fmt.Println(s)
			}
		}
	}()
	go func() {
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() {
			text := sc.Text()
			if strings.TrimSpace(text) == "" {
				continue
			}
			if err := c.Send(text); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	return <-done
}

func formatMessage(msg domain.Message) (string, bool) {
	switch msg.Type {
	case domain.MessageTypeSystem:
		return "* " + msg.Text, true
	case domain.MessageTypeMsg:
		return fmt.Sprintf("[%s] %s", msg.Name, msg.Text), true
	}
	return "", false
}
