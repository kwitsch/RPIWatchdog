package healthcheck

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const timeout = 5 * time.Second

// startServer runs a server on a temporary unix socket and a free TCP port and returns both addresses.
func startServer(t *testing.T) (server *Server, socketPath, address string) {
	t.Helper()

	socketPath = filepath.Join(t.TempDir(), "health.sock")
	server, err := Listen(t.Context(), socketPath, "127.0.0.1:0", timeout)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	server.Serve()

	return server, socketPath, server.listeners[1].Addr().String()
}

func TestServerAnswers(t *testing.T) {
	t.Parallel()

	_, socketPath, address := startServer(t)

	for range 3 {
		if err := CheckUnix(t.Context(), socketPath, timeout); err != nil {
			t.Errorf("unix: %v", err)
		}
		if err := CheckTCP(t.Context(), address, timeout); err != nil {
			t.Errorf("tcp: %v", err)
		}
	}
}

func TestListenWithoutTCP(t *testing.T) {
	t.Parallel()

	server, err := Listen(t.Context(), filepath.Join(t.TempDir(), "health.sock"), "", timeout)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()

	if len(server.listeners) != 1 {
		t.Errorf("%d listeners, want the unix socket only", len(server.listeners))
	}
}

func TestListenReplacesOldSocket(t *testing.T) {
	t.Parallel()

	socketPath := filepath.Join(t.TempDir(), "health.sock")
	if err := os.WriteFile(socketPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	server, err := Listen(t.Context(), socketPath, "", timeout)
	if err != nil {
		t.Fatal(err)
	}
	server.Close()
}

func TestListenFailsIfPortIsTaken(t *testing.T) {
	t.Parallel()

	_, _, address := startServer(t)

	socketPath := filepath.Join(t.TempDir(), "health.sock")
	if _, err := Listen(t.Context(), socketPath, address, timeout); err == nil {
		t.Fatal("no error")
	}
	if err := CheckUnix(t.Context(), socketPath, timeout); err == nil {
		t.Error("the unix socket is still open")
	}
}

// A client that disconnected without reading the answer stopped the service and with it the watchdog.
func TestServerSurvivesAbortedClients(t *testing.T) {
	t.Parallel()

	server, socketPath, address := startServer(t)

	for range 200 {
		unixConn, err := net.Dial("unix", socketPath)
		if err != nil {
			t.Fatal(err)
		}
		unixConn.Close()

		tcpConn, err := net.Dial("tcp", address)
		if err != nil {
			t.Fatal(err)
		}
		if err := tcpConn.(*net.TCPConn).SetLinger(0); err != nil {
			t.Fatal(err)
		}
		tcpConn.Close()
	}

	if err := CheckUnix(t.Context(), socketPath, timeout); err != nil {
		t.Errorf("unix: %v", err)
	}
	if err := CheckTCP(t.Context(), address, timeout); err != nil {
		t.Errorf("tcp: %v", err)
	}
	select {
	case err := <-server.Err():
		t.Errorf("server reported %v", err)
	default:
	}
}

func TestServerReportsClosedSocket(t *testing.T) {
	t.Parallel()

	server, _, _ := startServer(t)
	server.listeners[0].Close()

	select {
	case err := <-server.Err():
		if !errors.Is(err, net.ErrClosed) {
			t.Errorf("got %v, want %v", err, net.ErrClosed)
		}
	case <-time.After(timeout):
		t.Error("no error reported")
	}
}

func TestCheckFails(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		serve   func(net.Conn)
		timeout time.Duration
		want    string
	}{
		{"wrong answer", func(c net.Conn) { _, _ = c.Write([]byte("NO")) }, timeout, `received: "NO"`},
		{"closed without an answer", func(net.Conn) {}, timeout, "EOF"},
		{"no answer in time", func(c net.Conn) { _, _ = c.Read(make([]byte, 1)) }, 50 * time.Millisecond, "timeout"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				defer conn.Close()
				tt.serve(conn)
			}()

			err = CheckTCP(t.Context(), listener.Addr().String(), tt.timeout)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got %v, want an error with %q", err, tt.want)
			}
		})
	}
}

func TestCheckFailsWithoutServer(t *testing.T) {
	t.Parallel()

	if err := CheckUnix(t.Context(), filepath.Join(t.TempDir(), "missing.sock"), timeout); err == nil {
		t.Error("no error")
	}
}
