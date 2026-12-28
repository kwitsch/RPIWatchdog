package healthcheck

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"os"
	"time"

	"github.com/kwitsch/RPIWatchdog/internal/logger"
)

// Server answers health checks on a unix socket and optionally on TCP.
type Server struct {
	listeners    []net.Listener
	errs         chan error
	writeTimeout time.Duration
}

// Listen opens the unix socket, replacing one that an earlier run left behind, and a TCP socket if tcpAddress is not
// empty. Checks are answered after Serve is called.
func Listen(ctx context.Context, socketPath, tcpAddress string, writeTimeout time.Duration) (*Server, error) {
	if err := os.Remove(socketPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}

	var config net.ListenConfig
	unixSocket, err := config.Listen(ctx, "unix", socketPath)
	if err != nil {
		return nil, err
	}
	server := &Server{listeners: []net.Listener{unixSocket}, writeTimeout: writeTimeout}

	if tcpAddress != "" {
		tcpSocket, err := config.Listen(ctx, "tcp", tcpAddress)
		if err != nil {
			unixSocket.Close()
			return nil, err
		}
		server.listeners = append(server.listeners, tcpSocket)
	}

	// Every listener reports one error at most, so that none of them blocks.
	server.errs = make(chan error, len(server.listeners))

	return server, nil
}

// Serve answers health checks in the background until Close is called.
func (s *Server) Serve() {
	for _, listener := range s.listeners {
		go func() {
			s.errs <- s.accept(listener)
		}()
	}
}

// Err returns the channel that receives an error when a socket stops accepting connections.
func (s *Server) Err() <-chan error {
	return s.errs
}

// Close closes the sockets.
func (s *Server) Close() {
	for _, listener := range s.listeners {
		listener.Close()
	}
}

func (s *Server) accept(listener net.Listener) error {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return err
		}
		go s.answer(conn)
	}
}

// answer writes the message. A client that is gone before it got the message is no reason to stop the service: that
// would disarm the watchdog.
func (s *Server) answer(conn net.Conn) {
	defer conn.Close()

	err := conn.SetWriteDeadline(time.Now().Add(s.writeTimeout))
	if err == nil {
		_, err = conn.Write([]byte(message))
	}
	if err != nil {
		logger.LogVerbose("Health check client not answered: %v", err)
	}
}
