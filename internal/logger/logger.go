// Package logger writes the log of the program with the standard logger.
package logger

import (
	"log"
	"sync/atomic"
)

var verbose atomic.Bool

// SetVerbose turns the messages of LogVerbose on or off. They are off by default.
func SetVerbose(v bool) {
	verbose.Store(v)
}

// Log formats a message and writes it as one line.
func Log(format string, v ...any) {
	log.Printf(format, v...)
}

// LogVerbose does the same as Log if verbose logging is on.
func LogVerbose(format string, v ...any) {
	if verbose.Load() {
		log.Printf(format, v...)
	}
}
