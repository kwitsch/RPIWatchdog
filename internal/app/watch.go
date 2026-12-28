package app

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/kwitsch/RPIWatchdog/internal/config"
	"github.com/kwitsch/RPIWatchdog/internal/healthcheck"
	"github.com/kwitsch/RPIWatchdog/internal/logger"
	"github.com/kwitsch/RPIWatchdog/internal/watchdog"
)

// pingsPerTimeout is the number of health checks, and with it of pings, within the timeout of the device.
const pingsPerTimeout = 4

// watch runs the service.
func watch(ctx context.Context, cfg config.Config) int {
	tcpAddress := ""
	if cfg.ServeHealthSource {
		tcpAddress = fmt.Sprintf(":%d", healthcheck.Port)
	}
	server, err := healthcheck.Listen(ctx, healthcheck.SocketPath, tcpAddress, cfg.HealthCheckTimeout)
	if err != nil {
		logger.Log("Error creating health check server: %v", err)
		return exitHealthServerListen
	}
	defer server.Close()
	server.Serve()

	// SIGTERM is left out: it ends the process at once and the watchdog stays armed. See "Stopping" in README.md.
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)

	dev, err := openWatchdog(cfg)
	if err != nil {
		logger.Log("Error opening watchdog: %v", err)
		return exitWatchdogOpen
	}

	return keepAlive(dev, interrupt, server.Err(), func() error {
		logger.LogVerbose("Health check")
		err := sourceHealth(ctx, cfg)
		if err != nil {
			logger.LogVerbose(" - failed for %s with: %v", sourceName(cfg), err)
		} else {
			logger.LogVerbose(" - was successful for %s", sourceName(cfg))
		}
		return err
	})
}

func openWatchdog(cfg config.Config) (watchdog.Device, error) {
	if cfg.WithoutWatchdog {
		return watchdog.Disabled(), nil
	}

	return watchdog.Open()
}

// keepAlive pings dev after every successful check until an interrupt or an error ends it. A failed check only skips
// the ping: the device reboots the machine if no check succeeds within its timeout. However the function ends, it
// disarms dev.
func keepAlive(dev watchdog.Device, interrupt <-chan os.Signal, serverErr <-chan error, check func() error) (code int) {
	defer func() {
		if err := dev.Close(); err != nil {
			logger.Log("Error closing watchdog: %v", err)
			if code == exitOK {
				code = exitWatchdogClose
			}
		}
	}()

	ticker := time.NewTicker(dev.Timeout() / pingsPerTimeout)
	defer ticker.Stop()

	for {
		if check() == nil {
			if err := dev.Ping(); err != nil {
				logger.Log("Error keeping watchdog alive: %v", err)
				return exitWatchdogKeepAlive
			}
		}

		select {
		case <-interrupt:
			logger.LogVerbose("Interrupt signal received")
			return exitOK
		case err := <-serverErr:
			logger.Log("Error serving health check: %v", err)
			return exitHealthServerStopped
		case <-ticker.C:
		}
	}
}
