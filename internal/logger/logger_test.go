package logger

import (
	"bytes"
	"log"
	"testing"
)

func TestLog(t *testing.T) {
	var out bytes.Buffer
	flags := log.Flags()
	log.SetOutput(&out)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(t.Output())
		log.SetFlags(flags)
		SetVerbose(false)
	})

	Log("value %d", 1)
	LogVerbose("hidden %d", 2)
	SetVerbose(true)
	LogVerbose("shown %d", 3)

	if got, want := out.String(), "value 1\nshown 3\n"; got != want {
		t.Errorf("log is %q, want %q", got, want)
	}
}
