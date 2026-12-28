package watchdog

// These tests never call Open: on a Raspberry Pi it arms the watchdog of the machine that runs them.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

var errDevice = errors.New("device error")

type fakeHandle struct {
	timeoutErr error
	calls      []string
}

func (f *fakeHandle) Timeout() (time.Duration, error) {
	f.calls = append(f.calls, "timeout")
	return 15 * time.Second, f.timeoutErr
}

func (f *fakeHandle) Ping() error {
	f.calls = append(f.calls, "ping")
	return nil
}

func (f *fakeHandle) Close() error {
	f.calls = append(f.calls, "close")
	return nil
}

func devicePath(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "watchdog")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestOpen(t *testing.T) {
	t.Parallel()

	fake := &fakeHandle{}
	dev, err := open(devicePath(t), func() (handle, string, error) { return fake, "fake", nil })
	if err != nil {
		t.Fatal(err)
	}
	if got := dev.Timeout(); got != 15*time.Second {
		t.Errorf("timeout is %v", got)
	}
	if err := dev.Ping(); err != nil {
		t.Error(err)
	}
	if err := dev.Close(); err != nil {
		t.Error(err)
	}
	if want := []string{"timeout", "ping", "close"}; !slices.Equal(fake.calls, want) {
		t.Errorf("device calls are %v, want %v", fake.calls, want)
	}
}

func TestOpenWithoutDevice(t *testing.T) {
	t.Parallel()

	_, err := open(filepath.Join(t.TempDir(), "missing"), func() (handle, string, error) {
		t.Error("the device was opened")
		return nil, "", errDevice
	})
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("got %v, want %v", err, fs.ErrNotExist)
	}
}

func TestOpenFails(t *testing.T) {
	t.Parallel()

	_, err := open(devicePath(t), func() (handle, string, error) { return nil, "", errDevice })
	if !errors.Is(err, errDevice) {
		t.Errorf("got %v, want %v", err, errDevice)
	}
}

// An open device without a known timeout cannot be kept alive, so it has to be disarmed.
func TestOpenDisarmsDeviceWithoutTimeout(t *testing.T) {
	t.Parallel()

	fake := &fakeHandle{timeoutErr: errDevice}
	_, err := open(devicePath(t), func() (handle, string, error) { return fake, "fake", nil })
	if !errors.Is(err, errDevice) {
		t.Errorf("got %v, want %v", err, errDevice)
	}
	if want := []string{"timeout", "close"}; !slices.Equal(fake.calls, want) {
		t.Errorf("device calls are %v, want %v", fake.calls, want)
	}
}

func TestDisabled(t *testing.T) {
	t.Parallel()

	dev := Disabled()
	if got := dev.Timeout(); got != 30*time.Second {
		t.Errorf("timeout is %v", got)
	}
	if err := errors.Join(dev.Ping(), dev.Close()); err != nil {
		t.Error(err)
	}
}
