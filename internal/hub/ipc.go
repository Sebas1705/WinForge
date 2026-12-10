package hub

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

const LauncherURL = "winforge://launcher"

var ErrPipeUnavailable = errors.New("WinForge pipe is unavailable")

const ipcTimeout = 2 * time.Second

// Serve accepts one command per connection. It acknowledges a command before dispatching it
// so the quit handler can shut down the process without racing the reply.
func Serve(listener net.Listener, handle func(cmd string)) error {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return err
		}
		cmd := receive(conn)
		_ = conn.Close()
		if cmd != "" {
			handle(cmd)
		}
	}
}

func receive(conn net.Conn) string {
	if err := conn.SetDeadline(time.Now().Add(ipcTimeout)); err != nil {
		return ""
	}
	line, err := bufio.NewReaderSize(conn, 64).ReadSlice('\n')
	if err != nil {
		return ""
	}
	cmd := string(line[:len(line)-1])
	switch cmd {
	case "show", "quit":
		if _, err := io.WriteString(conn, "ok\n"); err == nil {
			return cmd
		}
	default:
		_, _ = io.WriteString(conn, "error\n")
	}
	return ""
}

// Send retries connections while the listener starts and waits for acknowledgement.
func Send(dial func() (net.Conn, error), cmd string) error {
	if strings.ContainsAny(cmd, "\r\n") {
		return fmt.Errorf("invalid WinForge command %q", cmd)
	}
	var dialErr error
	for attempt := 0; attempt < 12; attempt++ {
		if attempt != 0 {
			time.Sleep(75 * time.Millisecond)
		}
		conn, err := dial()
		if err != nil {
			dialErr = err
			continue
		}
		defer conn.Close()
		if err := conn.SetDeadline(time.Now().Add(ipcTimeout)); err != nil {
			return err
		}
		if _, err := io.WriteString(conn, cmd+"\n"); err != nil {
			return err
		}
		reply, err := bufio.NewReaderSize(conn, 64).ReadSlice('\n')
		if err != nil {
			return err
		}
		if string(reply) != "ok\n" {
			return fmt.Errorf("WinForge refused command %q", cmd)
		}
		return nil
	}
	return fmt.Errorf("%w: %w", ErrPipeUnavailable, dialErr)
}
