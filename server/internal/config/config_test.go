package config

import (
	"testing"
	"time"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestDefaults(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.LibraryPath != "/library" || c.DataPath != "/data" || c.Port != 8080 || c.ScanInterval != time.Hour ||
		c.ProbeConcurrency != 2 || c.IMDbRefresh != 168*time.Hour || c.FFprobePath != "ffprobe" {
		t.Errorf("%+v", c)
	}
}

func TestOverridesAndValidation(t *testing.T) {
	c, err := Load(env(map[string]string{"LIBRARY_PATH": "/mnt/movies/", "PORT": "9000", "LOG_LEVEL": "debug", "TMDB_API_KEY": " k "}))
	if err != nil || c.LibraryPath != "/mnt/movies" || c.Port != 9000 || c.TMDBAPIKey != "k" {
		t.Errorf("%+v %v", c, err)
	}
	for k, v := range map[string]string{"PORT": "x", "SCAN_INTERVAL": "5s", "PROBE_CONCURRENCY": "0", "IMDB_REFRESH": "nope", "LOG_LEVEL": "loud"} {
		if _, err := Load(env(map[string]string{k: v})); err == nil {
			t.Errorf("%s=%s accepted", k, v)
		}
	}
}
