package tmdb

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func detail(t *testing.T, js string) *Detail {
	t.Helper()
	var d Detail
	if err := json.Unmarshal([]byte(js), &d); err != nil {
		t.Fatal(err)
	}
	return &d
}

func str(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func year(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestEarliestTheatricalWins(t *testing.T) {
	d := detail(t, `{"id":10494,"title":"Perfect Blue","release_date":"1998-02-28",
	  "release_dates":{"results":[
	    {"iso_3166_1":"JP","release_dates":[{"type":3,"release_date":"1998-02-28"}]},
	    {"iso_3166_1":"US","release_dates":[{"type":1,"release_date":"1997-08-15"}]}]}}`)
	if str(d.PreferredReleaseDate()) != "1997-08-15" || year(d.Year()) != 1997 {
		t.Errorf("got %s %v", str(d.PreferredReleaseDate()), year(d.Year()))
	}
}

func TestSkipsNonTheatricalTypes(t *testing.T) {
	d := detail(t, `{"id":1,"title":"Direct To Streaming","release_date":"2000-01-01",
	  "release_dates":{"results":[{"iso_3166_1":"US","release_dates":[
	    {"type":4,"release_date":"1999-06-01"},{"type":5,"release_date":"1999-09-01"}]}]}}`)
	if str(d.PreferredReleaseDate()) != "2000-01-01" || year(d.Year()) != 2000 {
		t.Errorf("got %s", str(d.PreferredReleaseDate()))
	}
}

func TestFallbackWhenNoReleaseDates(t *testing.T) {
	d := detail(t, `{"id":2,"title":"Sparse","release_date":"1995-05-05"}`)
	if str(d.PreferredReleaseDate()) != "1995-05-05" || year(d.Year()) != 1995 {
		t.Errorf("got %s", str(d.PreferredReleaseDate()))
	}
}

func TestNoDates(t *testing.T) {
	d := detail(t, `{"id":3,"title":"Mystery"}`)
	if d.PreferredReleaseDate() != nil || d.Year() != nil {
		t.Error("expected nil")
	}
}

func TestStaticHelperMatches(t *testing.T) {
	d := detail(t, `{"id":4,"title":"X","release_date":"2010-12-01",
	  "release_dates":{"results":[{"iso_3166_1":"FR","release_dates":[{"type":2,"release_date":"2010-05-10"}]}]}}`)
	v := PreferredReleaseDate(d.ReleaseDates, d.ReleaseDate)
	if str(v) != str(d.PreferredReleaseDate()) || str(v) != "2010-05-10" {
		t.Errorf("got %s", str(v))
	}
}

func TestSearchRetriesWithoutDiacriticsAndBacksOff(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if n == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		if r.URL.Query().Get("api_key") != "k" {
			t.Errorf("missing api_key")
		}
		if r.URL.Query().Get("query") == "Le Samouraï" {
			w.Write([]byte(`{"results":[]}`))
			return
		}
		w.Write([]byte(`{"results":[{"id":5511,"title":"Le Samouraï","release_date":"1967-10-25"}]}`))
	}))
	defer srv.Close()
	c := New("k")
	c.BaseURL = srv.URL
	res, err := c.Search(context.Background(), "Le Samouraï", nil)
	if err != nil || len(res) != 1 || res[0].ID != 5511 || str(res[0].Year()) != "1967" {
		t.Fatalf("got %v %v", res, err)
	}
	if calls.Load() != 3 {
		t.Errorf("calls = %d", calls.Load())
	}
}

func TestUnconfigured(t *testing.T) {
	if _, err := New("  ").Details(context.Background(), 1); err != ErrNoKey {
		t.Errorf("got %v", err)
	}
}

func TestKeyTestUsesGivenKeyAndRedacts(t *testing.T) {
	const v3 = "0123456789abcdef0123456789abcdef"
	bearer := strings.Repeat("x", 60) + "." + strings.Repeat("y", 60)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/configuration" {
			t.Errorf("path %s", r.URL.Path)
		}
		if r.URL.Query().Get("api_key") == v3 || r.Header.Get("Authorization") == "Bearer "+bearer {
			w.Write([]byte(`{"images":{}}`))
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"status_message":"Invalid API key ` + r.URL.Query().Get("api_key") + `"}`))
	}))
	defer srv.Close()
	stored := ""
	c := NewDynamic(func() string { return stored })
	c.BaseURL = srv.URL
	ctx := context.Background()
	if err := c.Test(ctx, ""); err != ErrNoKey {
		t.Errorf("empty: %v", err)
	}
	if err := c.Test(ctx, v3); err != nil {
		t.Errorf("v3: %v", err)
	}
	if err := c.Test(ctx, bearer); err != nil {
		t.Errorf("bearer: %v", err)
	}
	stored = "badbadbadbad"
	if !c.Configured() {
		t.Error("dynamic key not seen")
	}
	err := c.Test(ctx, "")
	var he *HTTPError
	if !errors.As(err, &he) || he.Status != 401 || strings.Contains(err.Error(), stored) {
		t.Errorf("stored bad key: %v", err)
	}

	c.BaseURL = "http://127.0.0.1:1"
	if err := c.Test(ctx, v3); err == nil || strings.Contains(err.Error(), v3) {
		t.Errorf("transport error leaks key: %v", err)
	}
}
