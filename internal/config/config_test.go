package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		environ []string
		secrets map[string]string
		want    Config
	}{
		{
			name:    "defaults",
			environ: []string{"PATH=/bin", "RPIW_UNKNOWN=1"},
			want:    Config{HealthCheckTimeout: 3 * time.Second},
		},
		{
			name: "all settings",
			environ: []string{
				"RPIW_SERVEHEALTHSOURCE=true",
				"RPIW_USEHEALTHSOURCE=other:1111",
				"RPIW_VERBOSELOGGING=1",
				"RPIW_HEALTHCHECKTIMEOUT=7",
				"RPIW_WITHOUTWATCHDOG=T",
			},
			want: Config{
				ServeHealthSource:  true,
				UseHealthSource:    "other:1111",
				VerboseLogging:     true,
				HealthCheckTimeout: 7 * time.Second,
				WithoutWatchdog:    true,
			},
		},
		{
			// With 0 as the value every health check failed.
			name: "an empty value is unset",
			environ: []string{
				"RPIW_SERVEHEALTHSOURCE=",
				"RPIW_USEHEALTHSOURCE=",
				"RPIW_VERBOSELOGGING=",
				"RPIW_HEALTHCHECKTIMEOUT=",
				"RPIW_WITHOUTWATCHDOG=",
			},
			want: Config{HealthCheckTimeout: 3 * time.Second},
		},
		{
			// The image sets the upper case names, the user's variable follows in the environment.
			name:    "case of the name after the prefix does not matter, the last one wins",
			environ: []string{"RPIW_VERBOSELOGGING=false", "RPIW_VerboseLogging=true"},
			want:    Config{VerboseLogging: true, HealthCheckTimeout: 3 * time.Second},
		},
		{
			name:    "a secret wins over the environment",
			environ: []string{"RPIW_USEHEALTHSOURCE=env:1111", "RPIW_HEALTHCHECKTIMEOUT=5"},
			secrets: map[string]string{
				"RPIW_UseHealthSource":    " secret:1111\n",
				"RPIW_HEALTHCHECKTIMEOUT": "\n",
				"OTHER":                   "ignored",
			},
			want: Config{UseHealthSource: "secret:1111", HealthCheckTimeout: 5 * time.Second},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			for name, value := range tt.secrets {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			got, err := Load(tt.environ, dir)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLoadWithoutSecretsDir(t *testing.T) {
	t.Parallel()

	got, err := Load([]string{"RPIW_VERBOSELOGGING=true"}, filepath.Join(t.TempDir(), "missing"))
	if err != nil {
		t.Fatal(err)
	}
	if !got.VerboseLogging {
		t.Error("the environment was not read")
	}
}

func TestLoadSkipsUnreadableSecret(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.Symlink(filepath.Join(dir, "missing"), filepath.Join(dir, "RPIW_USEHEALTHSOURCE")); err != nil {
		t.Fatal(err)
	}

	got, err := Load([]string{"RPIW_USEHEALTHSOURCE=env:1111"}, dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.UseHealthSource != "env:1111" {
		t.Errorf("health source is %q", got.UseHealthSource)
	}
}

func TestLoadRefusesInvalidValues(t *testing.T) {
	t.Parallel()

	for _, entry := range []string{
		"RPIW_SERVEHEALTHSOURCE=yes",
		"RPIW_VERBOSELOGGING=2",
		"RPIW_WITHOUTWATCHDOG=on",
		"RPIW_HEALTHCHECKTIMEOUT=3s",
		"RPIW_HEALTHCHECKTIMEOUT=0",
		"RPIW_HEALTHCHECKTIMEOUT=-1",
		"RPIW_HEALTHCHECKTIMEOUT=99999999999",
	} {
		t.Run(entry, func(t *testing.T) {
			t.Parallel()

			_, err := Load([]string{entry}, t.TempDir())
			if err == nil {
				t.Fatal("no error")
			}
			if name, _, _ := strings.Cut(entry, "="); !strings.Contains(err.Error(), name) {
				t.Errorf("error %q does not name the variable", err)
			}
		})
	}
}
