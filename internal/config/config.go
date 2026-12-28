// Package config reads the settings from the environment and from Docker secrets.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/kwitsch/RPIWatchdog/internal/logger"
)

const (
	// SecretsDir is the directory in which Docker mounts secrets.
	SecretsDir = "/run/secrets"

	prefix             = "RPIW_"
	serveHealthSource  = prefix + "SERVEHEALTHSOURCE"
	useHealthSource    = prefix + "USEHEALTHSOURCE"
	verboseLogging     = prefix + "VERBOSELOGGING"
	healthCheckTimeout = prefix + "HEALTHCHECKTIMEOUT"
	withoutWatchdog    = prefix + "WITHOUTWATCHDOG"
)

// Config is the configuration of the program.
type Config struct {
	// ServeHealthSource offers the health check on TCP port 1111, so that another instance can use it.
	ServeHealthSource bool
	// UseHealthSource is the host and port of the health source. If it is empty, the program checks itself.
	UseHealthSource string
	// VerboseLogging turns on additional log messages.
	VerboseLogging bool
	// HealthCheckTimeout is the time a connected health source has to answer.
	HealthCheckTimeout time.Duration
	// WithoutWatchdog leaves the watchdog device alone. It is meant for tests only.
	WithoutWatchdog bool
}

// Load reads the settings from the variables in environ ("NAME=value") and from the files in secretsDir. A secret wins
// over a variable of the same name. An empty value counts as unset.
func Load(environ []string, secretsDir string) (Config, error) {
	values := make(map[string]string)
	for _, entry := range environ {
		name, value, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(name, prefix) {
			values[strings.ToUpper(name)] = value
		}
	}
	loadSecrets(values, secretsDir)

	cfg := Config{
		UseHealthSource:    values[useHealthSource],
		HealthCheckTimeout: 3 * time.Second,
	}
	err := errors.Join(
		parseBool(values, serveHealthSource, &cfg.ServeHealthSource),
		parseBool(values, verboseLogging, &cfg.VerboseLogging),
		parseSeconds(values, healthCheckTimeout, &cfg.HealthCheckTimeout),
		parseBool(values, withoutWatchdog, &cfg.WithoutWatchdog),
	)
	if err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// LogVerbose writes the configuration to the verbose log.
func (c Config) LogVerbose() {
	logger.LogVerbose("----------------------------------------------")
	logger.LogVerbose("Configuration:")
	logger.LogVerbose(" - ServeHealthSource: %t", c.ServeHealthSource)
	logger.LogVerbose(" - UseHealthSource: %s", c.UseHealthSource)
	logger.LogVerbose(" - VerboseLogging: %t", c.VerboseLogging)
	logger.LogVerbose(" - HealthCheckTimeout: %d", int(c.HealthCheckTimeout.Seconds()))
	logger.LogVerbose(" - WithoutWatchdog: %t", c.WithoutWatchdog)
	logger.LogVerbose("----------------------------------------------")
}

// loadSecrets adds the secrets to values. A secret that cannot be read is logged and skipped.
func loadSecrets(values map[string]string, dir string) {
	files, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		logger.Log("Error reading secrets: %v", err)
	}

	for _, file := range files {
		if file.IsDir() || !strings.HasPrefix(file.Name(), prefix) {
			continue
		}
		content, err := os.ReadFile(filepath.Join(dir, file.Name())) //nolint:gosec // the directory is a constant outside of tests
		if err != nil {
			logger.Log("Error reading secret: %v", err)
			continue
		}
		if value := strings.TrimSpace(string(content)); value != "" {
			values[strings.ToUpper(file.Name())] = value
		}
	}
}

func parseBool(values map[string]string, name string, target *bool) error {
	value := values[name]
	if value == "" {
		return nil
	}

	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fmt.Errorf("%s: %q is not true or false", name, value)
	}
	*target = parsed

	return nil
}

// parseSeconds refuses 0 and less: every health check would fail at once, and the watchdog would reboot the machine again
// and again.
func parseSeconds(values map[string]string, name string, target *time.Duration) error {
	value := values[name]
	if value == "" {
		return nil
	}

	parsed, err := strconv.ParseInt(value, 0, 32)
	if err != nil || parsed < 1 {
		return fmt.Errorf("%s: %q is not a number of seconds above 0", name, value)
	}
	*target = time.Duration(parsed) * time.Second

	return nil
}
