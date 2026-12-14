// Package config reads the server's environment.
package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	TMDBAPIKey       string
	LibraryPath      string
	DataPath         string
	Port             int
	ScanInterval     time.Duration
	ProbeConcurrency int
	IMDbRefresh      time.Duration
	FFprobePath      string
	LogLevel         slog.Level
}

func Load(getenv func(string) string) (Config, error) {
	get := func(k, def string) string {
		if v := strings.TrimSpace(getenv(k)); v != "" {
			return v
		}
		return def
	}
	c := Config{
		TMDBAPIKey:  strings.TrimSpace(getenv("TMDB_API_KEY")),
		LibraryPath: strings.TrimRight(get("LIBRARY_PATH", "/library"), "/"),
		DataPath:    get("DATA_PATH", "/data"),
		FFprobePath: get("FFPROBE_PATH", "ffprobe"),
	}
	if c.LibraryPath == "" {
		c.LibraryPath = "/"
	}
	var err error
	if c.Port, err = strconv.Atoi(get("PORT", "8080")); err != nil || c.Port <= 0 || c.Port > 65535 {
		return c, fmt.Errorf("PORT: invalid value %q", get("PORT", ""))
	}
	if c.ScanInterval, err = time.ParseDuration(get("SCAN_INTERVAL", "1h")); err != nil || c.ScanInterval < time.Minute {
		return c, fmt.Errorf("SCAN_INTERVAL: want a duration ≥ 1m, got %q", get("SCAN_INTERVAL", ""))
	}
	if c.ProbeConcurrency, err = strconv.Atoi(get("PROBE_CONCURRENCY", "2")); err != nil || c.ProbeConcurrency < 1 || c.ProbeConcurrency > 32 {
		return c, fmt.Errorf("PROBE_CONCURRENCY: want 1–32, got %q", get("PROBE_CONCURRENCY", ""))
	}
	if c.IMDbRefresh, err = time.ParseDuration(get("IMDB_REFRESH", "168h")); err != nil || c.IMDbRefresh < time.Hour {
		return c, fmt.Errorf("IMDB_REFRESH: want a duration ≥ 1h, got %q", get("IMDB_REFRESH", ""))
	}
	if err := c.LogLevel.UnmarshalText([]byte(get("LOG_LEVEL", "info"))); err != nil {
		return c, fmt.Errorf("LOG_LEVEL: %w", err)
	}
	return c, nil
}

func FromEnv() (Config, error) { return Load(os.Getenv) }
