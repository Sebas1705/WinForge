package hub

import (
	"errors"
	"net"
	"testing"
)

type singleConnListener struct {
	net.Listener
	conn net.Conn
}

func (l *singleConnListener) Accept() (net.Conn, error) {
	if l.conn == nil {
		return nil, net.ErrClosed
	}
	conn := l.conn
	l.conn = nil
	return conn, nil
}

func TestIPCAcknowledgesKnownCommandsAndRefusesUnknown(t *testing.T) {
	for _, cmd := range []string{"show", "quit", "unknown"} {
		t.Run(cmd, func(t *testing.T) {
			client, server := net.Pipe()
			defer client.Close()
			handled := make(chan string, 1)
			done := make(chan error, 1)
			go func() {
				done <- Serve(&singleConnListener{conn: server}, func(cmd string) { handled <- cmd })
			}()
			err := Send(func() (net.Conn, error) { return client, nil }, cmd)
			if serveErr := <-done; !errors.Is(serveErr, net.ErrClosed) {
				t.Fatalf("Serve() = %v", serveErr)
			}
			close(handled)
			if cmd == "unknown" {
				if got := <-handled; err == nil || got != "" {
					t.Fatalf("unknown command was accepted: command %q, error %v", got, err)
				}
			} else if got := <-handled; err != nil || got != cmd {
				t.Fatalf("handled %q, sending %q returned %v", got, cmd, err)
			}
		})
	}
}

func TestSendRetriesUntilListenerIsReady(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	attempts := 0
	done := make(chan string, 1)
	go func() {
		defer server.Close()
		done <- receive(server)
	}()
	err := Send(func() (net.Conn, error) {
		attempts++
		if attempts < 3 {
			return nil, errors.New("listener is starting")
		}
		return client, nil
	}, "show")
	if got := <-done; err != nil || attempts != 3 || got != "show" {
		t.Fatalf("Send() returned %v after %d attempts, received %q", err, attempts, got)
	}
}
