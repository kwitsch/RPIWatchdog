package app

import (
	"errors"
	"os"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

const deviceTimeout = 15 * time.Second

var errTest = errors.New("test error")

// fakeDevice records when it is pinged and closed, as the time since the start of the test.
type fakeDevice struct {
	start    time.Time
	pingErr  error
	closeErr error
	pings    []time.Duration
	closes   []time.Duration
}

func (f *fakeDevice) Timeout() time.Duration { return deviceTimeout }

func (f *fakeDevice) Ping() error {
	f.pings = append(f.pings, time.Since(f.start))
	return f.pingErr
}

func (f *fakeDevice) Close() error {
	f.closes = append(f.closes, time.Since(f.start))
	return f.closeErr
}

func (f *fakeDevice) expect(t *testing.T, pings []time.Duration, closed time.Duration) {
	t.Helper()

	if !slices.Equal(f.pings, pings) {
		t.Errorf("pings at %v, want %v", f.pings, pings)
	}
	if want := []time.Duration{closed}; !slices.Equal(f.closes, want) {
		t.Errorf("closed at %v, want %v", f.closes, want)
	}
}

func healthy() error { return nil }

// interruptAfter returns a channel that delivers an interrupt after d.
func interruptAfter(d time.Duration) <-chan os.Signal {
	interrupt := make(chan os.Signal, 1)
	time.AfterFunc(d, func() { interrupt <- os.Interrupt })
	return interrupt
}

func TestKeepAlivePingsFourTimesPerTimeout(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		dev := &fakeDevice{start: time.Now()}

		code := keepAlive(dev, interruptAfter(16*time.Second), nil, healthy)

		if code != exitOK {
			t.Errorf("exit code %d, want %d", code, exitOK)
		}
		dev.expect(t, []time.Duration{
			0,
			3750 * time.Millisecond,
			7500 * time.Millisecond,
			11250 * time.Millisecond,
			15 * time.Second,
		}, 16*time.Second)
	})
}

// A failed check must neither ping nor disarm the device: that is what makes an unhealthy machine reboot.
func TestKeepAliveSkipsPingWhileUnhealthy(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		dev := &fakeDevice{start: time.Now()}
		check := func() error {
			if since := time.Since(dev.start); since > 0 && since < 11*time.Second {
				return errTest
			}
			return nil
		}

		keepAlive(dev, interruptAfter(12*time.Second), nil, check)

		dev.expect(t, []time.Duration{0, 11250 * time.Millisecond}, 12*time.Second)
	})
}

// A check that blocks longer than the interval must not cause a burst of pings afterwards.
func TestKeepAliveWithSlowCheck(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		dev := &fakeDevice{start: time.Now()}
		first := true
		check := func() error {
			if first {
				first = false
				time.Sleep(9 * time.Second)
			}
			return nil
		}

		keepAlive(dev, interruptAfter(12*time.Second), nil, check)

		dev.expect(t, []time.Duration{9 * time.Second, 9 * time.Second, 11250 * time.Millisecond}, 12*time.Second)
	})
}

func TestKeepAliveEndsDisarmed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		dev       fakeDevice
		serverErr error
		want      int
	}{
		{"interrupt", fakeDevice{}, nil, exitOK},
		{"interrupt, disarming fails", fakeDevice{closeErr: errTest}, nil, exitWatchdogClose},
		{"health check server stopped", fakeDevice{}, errTest, exitHealthServerStopped},
		{"ping fails", fakeDevice{pingErr: errTest}, nil, exitWatchdogKeepAlive},
		{"ping and disarming fail", fakeDevice{pingErr: errTest, closeErr: errTest}, nil, exitWatchdogKeepAlive},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				dev := &tt.dev
				dev.start = time.Now()
				serverErr := make(chan error, 1)
				interrupt := make(<-chan os.Signal)
				if tt.serverErr != nil {
					serverErr <- tt.serverErr
				} else {
					interrupt = interruptAfter(0)
				}

				if code := keepAlive(dev, interrupt, serverErr, healthy); code != tt.want {
					t.Errorf("exit code %d, want %d", code, tt.want)
				}
				dev.expect(t, []time.Duration{0}, 0)
			})
		})
	}
}
