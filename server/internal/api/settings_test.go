package api

import (
	"context"
	"strings"
	"testing"

	"github.com/python2121/movie-stats/server/internal/tmdb"
)

type fakeTMDB struct{ keys []string }

func (f *fakeTMDB) Test(ctx context.Context, key string) error {
	f.keys = append(f.keys, key)
	switch key {
	case "good":
		return nil
	case "":
		return tmdb.ErrNoKey
	}
	return &tmdb.HTTPError{Status: 401, Body: `{"status_message":"Invalid API key"}`}
}

func TestSettingsRoundTrip(t *testing.T) {
	s, sc := seed(t)
	var v settingsView
	if rec := do(t, s, "GET", "/api/settings", "", &v); rec.Code != 200 || !v.TMDBKeySet || *v.TMDBKeyHint != "…0123" ||
		v.ScanInterval != "24h" || v.ProbeConcurrency != 2 || v.IMDbRefresh != "720h" {
		t.Fatalf("%d %+v", rec.Code, v)
	}

	rec := do(t, s, "PUT", "/api/settings", `{"scanInterval":"30m","probeConcurrency":4,"imdbRefresh":"2160h"}`, &v)
	if rec.Code != 200 || v.ScanInterval != "30m" || v.ProbeConcurrency != 4 || v.IMDbRefresh != "2160h" || !v.TMDBKeySet {
		t.Fatalf("%d %+v", rec.Code, v)
	}
	if sc.rearmed != 1 || sc.triggered != 0 {
		t.Errorf("interval change: rearmed %d triggered %d", sc.rearmed, sc.triggered)
	}

	do(t, s, "PUT", "/api/settings", `{"tmdbApiKey":""}`, &v)
	var st map[string]any
	do(t, s, "GET", "/api/status", "", &st)
	if v.TMDBKeySet || v.TMDBKeyHint != nil || st["tmdbConfigured"] != false {
		t.Errorf("cleared: %+v %v", v, st["tmdbConfigured"])
	}

	const key = "abcdef0123456789abcdef012345ab08"
	rec = do(t, s, "PUT", "/api/settings", `{"tmdbApiKey":" `+key+` "}`, &v)
	if strings.Contains(rec.Body.String(), key[:20]) || *v.TMDBKeyHint != "…ab08" || sc.triggered != 1 || sc.rearmed != 1 {
		t.Errorf("new key: %s triggered %d rearmed %d", rec.Body.String(), sc.triggered, sc.rearmed)
	}
	do(t, s, "PUT", "/api/settings", `{"tmdbApiKey":"another-key-1234"}`, &v)
	if sc.triggered != 1 {
		t.Errorf("replacing a key triggered a scan")
	}
	do(t, s, "GET", "/api/status", "", &st)
	if st["tmdbConfigured"] != true {
		t.Error("status not configured")
	}
}

func TestSettingsValidation(t *testing.T) {
	s, sc := seed(t)
	for _, body := range []string{
		`{"scanInterval":"30s"}`, `{"scanInterval":"often"}`, `{"imdbRefresh":"30m"}`,
		`{"probeConcurrency":0}`, `{"probeConcurrency":9}`, `{"probeConcurrency":"2"}`,
		`{"scanInterval":"2h","probeConcurrency":12}`, `not json`,
	} {
		var e map[string]string
		if rec := do(t, s, "PUT", "/api/settings", body, &e); rec.Code != 400 || e["error"] == "" {
			t.Errorf("%s → %d %v", body, rec.Code, e)
		}
	}
	var v settingsView
	do(t, s, "GET", "/api/settings", "", &v)
	if v.ScanInterval != "24h" || v.ProbeConcurrency != 2 || sc.rearmed != 0 {
		t.Errorf("rejected bodies changed settings: %+v", v)
	}
}

func TestTMDBKeyTest(t *testing.T) {
	s, _ := seed(t)
	ft := &fakeTMDB{}
	s.opt.TMDB = ft
	type result struct {
		OK    bool    `json:"ok"`
		Error *string `json:"error"`
	}
	var r result
	if rec := do(t, s, "POST", "/api/settings/tmdb/test", `{"tmdbApiKey":"good"}`, &r); rec.Code != 200 || !r.OK || r.Error != nil {
		t.Errorf("good: %d %+v", rec.Code, r)
	}
	if do(t, s, "POST", "/api/settings/tmdb/test", `{"tmdbApiKey":"bad"}`, &r); r.OK || r.Error == nil || *r.Error != "TMDB rejected the key." {
		t.Errorf("bad: %+v", r)
	}
	if do(t, s, "POST", "/api/settings/tmdb/test", "", &r); r.OK || *r.Error != "No key entered and none is saved." {
		t.Errorf("empty: %+v", r)
	}
	if len(ft.keys) != 3 || ft.keys[2] != "" {
		t.Errorf("keys passed: %q", ft.keys)
	}
}
