package app

import (
	"net"
	"testing"
)

// These tests never run the option watch: on a Raspberry Pi it arms the watchdog of the machine that runs them.

func TestRunWithoutValidOption(t *testing.T) {
	for _, option := range []string{"", "unknown", "Watch"} {
		if code := Run(t.Context(), option); code != exitFailed {
			t.Errorf("option %q: exit code %d, want %d", option, code, exitFailed)
		}
	}
}

func TestRunWithInvalidConfig(t *testing.T) {
	t.Setenv("RPIW_HEALTHCHECKTIMEOUT", "3s")

	for option, want := range map[string]int{
		optionSourcecheck: exitConfig,
		optionHealthcheck: exitFailed,
	} {
		if code := Run(t.Context(), option); code != want {
			t.Errorf("option %q: exit code %d, want %d", option, code, want)
		}
	}
}

func TestSourcecheck(t *testing.T) {
	source, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	go func() {
		for {
			conn, err := source.Accept()
			if err != nil {
				return
			}
			_, _ = conn.Write([]byte("OK"))
			conn.Close()
		}
	}()

	t.Setenv("RPIW_USEHEALTHSOURCE", source.Addr().String())
	if code := Run(t.Context(), optionSourcecheck); code != exitOK {
		t.Errorf("exit code %d with a healthy source", code)
	}

	source.Close()
	if code := Run(t.Context(), optionSourcecheck); code != exitFailed {
		t.Errorf("exit code %d without a source", code)
	}
}
