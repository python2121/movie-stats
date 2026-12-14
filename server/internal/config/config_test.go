package config

import (
	"testing"

	"github.com/python2121/movie-stats/server/internal/settings"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestDefaults(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.LibraryPath != "/library" || c.DataPath != "/data" || c.Port != 8080 || c.FFprobePath != "ffprobe" {
		t.Errorf("%+v", c)
	}
	for k, v := range c.Seeds {
		if v != "" {
			t.Errorf("seed %s = %q", k, v)
		}
	}
}

func TestOverridesAndValidation(t *testing.T) {
	c, err := Load(env(map[string]string{"LIBRARY_PATH": "/mnt/movies/", "PORT": "9000", "LOG_LEVEL": "debug", "TMDB_API_KEY": " k ", "SCAN_INTERVAL": "5s"}))
	if err != nil || c.LibraryPath != "/mnt/movies" || c.Port != 9000 || c.Seeds[settings.KeyTMDBAPIKey] != " k " || c.Seeds[settings.KeyScanInterval] != "5s" {
		t.Errorf("%+v %v", c, err)
	}
	for k, v := range map[string]string{"PORT": "x", "LOG_LEVEL": "loud"} {
		if _, err := Load(env(map[string]string{k: v})); err == nil {
			t.Errorf("%s=%s accepted", k, v)
		}
	}
}
