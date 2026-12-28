// Package healthcheck answers and performs the health checks of the program. The protocol is one message: the server
// writes "OK" to every connection and closes it.
package healthcheck

import (
	"context"
	"fmt"
	"io"
	"net"
	"time"
)

const (
	// Port is the TCP port on which the health check is offered to other instances.
	Port = 1111
	// SocketPath is the unix socket of the health check in the container.
	SocketPath = "/app/rpiwatchdog.sock"

	message = "OK"
)

// CheckUnix checks the health through a unix socket.
func CheckUnix(ctx context.Context, socketPath string, timeout time.Duration) error {
	return check(ctx, "unix", socketPath, timeout)
}

// CheckTCP checks the health through the server at address (host:port).
func CheckTCP(ctx context.Context, address string, timeout time.Duration) error {
	return check(ctx, "tcp", address, timeout)
}

// check connects and expects the message within timeout. The timeout does not include the connection setup: a source
// that is slow to connect but healthy must not lead to a reboot.
func check(ctx context.Context, network, address string, timeout time.Duration) error {
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, network, address)
	if err != nil {
		return err
	}
	defer conn.Close()

	if err := conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return err
	}
	buf := make([]byte, len(message))
	if _, err := io.ReadFull(conn, buf); err != nil {
		return err
	}
	if string(buf) != message {
		return fmt.Errorf("health check failed (received: %q, expected: %q)", buf, message)
	}

	return nil
}
