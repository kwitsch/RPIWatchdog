// Package watchdog controls the hardware watchdog of the machine. An open watchdog reboots the machine if it is not
// pinged within its timeout.
package watchdog

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	driver "github.com/mdlayher/watchdog"

	"github.com/kwitsch/RPIWatchdog/internal/logger"
)

const (
	// DevicePath is the device that Open uses. The driver package has the same path built in.
	DevicePath = "/dev/watchdog"

	disabledTimeout = 30 * time.Second
)

// Device is an open watchdog.
type Device interface {
	// Timeout returns the time after the last ping at which the machine reboots.
	Timeout() time.Duration
	// Ping restarts the timeout.
	Ping() error
	// Close disarms and closes the watchdog.
	Close() error
}

// handle is the part of driver.Device that the package uses.
type handle interface {
	Timeout() (time.Duration, error)
	Ping() error
	Close() error
}

// Open opens the watchdog device, which arms it.
func Open() (Device, error) {
	return open(DevicePath, func() (handle, string, error) {
		device, err := driver.Open()
		if err != nil {
			return nil, "", err
		}

		return device, device.Identity, nil
	})
}

func open(path string, openHandle func() (handle, string, error)) (Device, error) {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("watchdog device does not exist: %w", err)
	}

	dev, identity, err := openHandle()
	if err != nil {
		return nil, fmt.Errorf("open watchdog: %w", err)
	}

	timeout, err := dev.Timeout()
	if err != nil {
		return nil, errors.Join(fmt.Errorf("get watchdog timeout: %w", err), dev.Close())
	}

	logger.LogVerbose("Watchdog:")
	logger.LogVerbose(" - Driver: %s", identity)
	logger.LogVerbose(" - Timeout: %v", timeout)
	logger.LogVerbose("----------------------------------------------")

	return &hardware{handle: dev, timeout: timeout}, nil
}

type hardware struct {
	handle  handle
	timeout time.Duration
}

func (h *hardware) Timeout() time.Duration {
	return h.timeout
}

func (h *hardware) Ping() error {
	logger.LogVerbose("Watchdog - keep alive called")
	return h.handle.Ping()
}

func (h *hardware) Close() error {
	logger.LogVerbose("Watchdog - close called")
	return h.handle.Close()
}

// Disabled returns a stand-in that never touches a device.
func Disabled() Device {
	logger.Log("!!!!!!!!!!!!!!!!!!!!!!!!!!")
	logger.Log("!! Watchdog is disabled !!")
	logger.Log("!!!!!!!!!!!!!!!!!!!!!!!!!!")

	return disabled{}
}

type disabled struct{}

func (disabled) Timeout() time.Duration {
	return disabledTimeout
}

func (disabled) Ping() error {
	logger.Log("! Watchdog is disabled ! - keep alive not called")
	return nil
}

func (disabled) Close() error {
	logger.Log("! Watchdog is disabled ! - close not called")
	return nil
}
