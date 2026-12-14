// Package config reads the server's environment. Nothing is required: the
// Docker image presets the paths, and everything a user edits lives in the
// database (internal/settings). The optional setting variables only seed it.
package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"

	"github.com/python2121/movie-stats/server/internal/settings"
)

type Config struct {
	LibraryPath string
	DataPath    string
	Port        int
	FFprobePath string
	LogLevel    slog.Level
	Seeds       settings.Seeds
}

func Load(getenv func(string) string) (Config, error) {
	get := func(k, def string) string {
		if v := strings.TrimSpace(getenv(k)); v != "" {
			return v
		}
		return def
	}
	c := Config{
		LibraryPath: strings.TrimRight(get("LIBRARY_PATH", "/library"), "/"),
		DataPath:    get("DATA_PATH", "/data"),
		FFprobePath: get("FFPROBE_PATH", "ffprobe"),
		Seeds: settings.Seeds{
			settings.KeyTMDBAPIKey:       getenv("TMDB_API_KEY"),
			settings.KeyScanInterval:     getenv("SCAN_INTERVAL"),
			settings.KeyProbeConcurrency: getenv("PROBE_CONCURRENCY"),
			settings.KeyIMDbRefresh:      getenv("IMDB_REFRESH"),
		},
	}
	if c.LibraryPath == "" {
		c.LibraryPath = "/"
	}
	var err error
	if c.Port, err = strconv.Atoi(get("PORT", "8080")); err != nil || c.Port <= 0 || c.Port > 65535 {
		return c, fmt.Errorf("PORT: invalid value %q", get("PORT", ""))
	}
	if err := c.LogLevel.UnmarshalText([]byte(get("LOG_LEVEL", "info"))); err != nil {
		return c, fmt.Errorf("LOG_LEVEL: %w", err)
	}
	return c, nil
}

func FromEnv() (Config, error) { return Load(os.Getenv) }
