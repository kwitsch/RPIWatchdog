// Package app contains the options of the command line.
package app

import (
	"context"
	"os"

	"github.com/kwitsch/RPIWatchdog/internal/config"
	"github.com/kwitsch/RPIWatchdog/internal/healthcheck"
	"github.com/kwitsch/RPIWatchdog/internal/logger"
)

const (
	optionWatch       = "watch"
	optionHealthcheck = "healthcheck"
	optionSourcecheck = "sourcecheck"
)

// The exit codes are documented in README.md.
const (
	exitOK                  = 0
	exitFailed              = 1
	exitConfig              = 2
	exitHealthServerListen  = 5
	exitHealthServerStopped = 6
	exitWatchdogOpen        = 8
	exitWatchdogKeepAlive   = 9
	exitWatchdogClose       = 10
)

// Run executes an option and returns the exit code.
func Run(ctx context.Context, option string) int {
	switch option {
	case optionWatch, optionHealthcheck, optionSourcecheck:
	case "":
		logger.Log("No option provided")
		help()
		return exitFailed
	default:
		logger.Log("Invalid option: %s", option)
		help()
		return exitFailed
	}

	if option == optionWatch {
		logger.Log("Start RPIWatchdog service")
	}

	cfg, err := config.Load(os.Environ(), config.SecretsDir)
	if err != nil {
		logger.Log("Error reading config: %v", err)
		if option == optionHealthcheck {
			return exitFailed // Docker knows only 0 and 1 for a health check
		}
		return exitConfig
	}
	logger.SetVerbose(cfg.VerboseLogging)
	cfg.LogVerbose()

	switch option {
	case optionHealthcheck:
		return checkService(ctx, cfg)
	case optionSourcecheck:
		return checkSource(ctx, cfg)
	default:
		return watch(ctx, cfg)
	}
}

func help() {
	logger.Log("Usage: rpiwatchdog [option]")
	logger.Log("Options:")
	logger.Log("\t- %s : activate the watchdog device and keep it alive while the health source is healthy", optionWatch)
	logger.Log("\t- %s : check the health of the service", optionHealthcheck)
	logger.Log("\t- %s : check the health of the health source", optionSourcecheck)
}

// checkService is the health check of the container.
func checkService(ctx context.Context, cfg config.Config) int {
	if err := healthcheck.CheckUnix(ctx, healthcheck.SocketPath, cfg.HealthCheckTimeout); err != nil {
		logger.LogVerbose("Health check failed: %v", err)
		return exitFailed
	}

	logger.LogVerbose("Health check successful")

	return exitOK
}

// checkSource checks the health source once and logs the result.
func checkSource(ctx context.Context, cfg config.Config) int {
	name := sourceName(cfg)
	if err := sourceHealth(ctx, cfg); err != nil {
		logger.Log("Health check for %s failed: %v", name, err)
		return exitFailed
	}

	logger.Log("Health check for %s was successful", name)

	return exitOK
}

func sourceHealth(ctx context.Context, cfg config.Config) error {
	if cfg.UseHealthSource == "" {
		return healthcheck.CheckUnix(ctx, healthcheck.SocketPath, cfg.HealthCheckTimeout)
	}

	return healthcheck.CheckTCP(ctx, cfg.UseHealthSource, cfg.HealthCheckTimeout)
}

func sourceName(cfg config.Config) string {
	if cfg.UseHealthSource == "" {
		return healthcheck.SocketPath
	}

	return cfg.UseHealthSource
}
