// Command rpiwatchdog keeps the hardware watchdog of a Raspberry Pi alive as long as a health check succeeds.
package main

import (
	"context"
	"os"
	_ "time/tzdata" // the image has no time zone files; with it TZ sets the zone of the log

	"github.com/kwitsch/RPIWatchdog/internal/app"
	"github.com/kwitsch/RPIWatchdog/internal/logger"
)

func main() {
	option := ""
	if len(os.Args) > 1 {
		option = os.Args[1]
	}

	exitCode := app.Run(context.Background(), option)

	logger.LogVerbose("Exit code: %d", exitCode)

	os.Exit(exitCode)
}
