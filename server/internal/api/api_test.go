package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/python2121/movie-stats/server/internal/probe"
	"github.com/python2121/movie-stats/server/internal/scan"
	"github.com/python2121/movie-stats/server/internal/settings"
	"github.com/python2121/movie-stats/server/internal/store"
	"github.com/python2121/movie-stats/server/internal/tmdb"
)

type fakeScanner struct{ triggered, rearmed int }

func (f *fakeScanner) Trigger()            { f.triggered++ }
func (f *fakeScanner) Rearm()              { f.rearmed++ }
func (f *fakeScanner) Status() scan.Status { return scan.Status{Scanning: f.triggered > 0} }

const (
	heat4k   = "Heat (1995) {tmdb-949}/Heat (1995) {tmdb-949} [4K Remux].mkv"
	heat1080 = "Heat (1995) {tmdb-949}/Heat (1995) {tmdb-949} [1080p].mkv"
	heatCut  = "Heat (1995) {tmdb-949}/Heat (1995) {tmdb-949} {edition-Director's Cut}.mkv"
	matrix   = "The Matrix (1999) {tmdb-603}/The Matrix (1999) {tmdb-603}.mkv"
	loose    = "Home & Away/Random.Home.Video.2019.mkv"
)

func seed(t *testing.T) (*Server, *fakeScanner) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "m.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	var scanned []store.Scanned
	sizes := map[string]int64{heat4k: 60 << 30, heat1080: 10 << 30, heatCut: 20 << 30, matrix: 30 << 30, loose: 1 << 30}
	for _, p := range []string{heat4k, heat1080, heatCut, matrix, loose} {
		scanned = append(scanned, store.Scanned{RelPath: p, Filename: filepath.Base(p), Size: sizes[p], MTime: 1})
	}
	if _, _, err := st.ReconcileFiles(ctx, scanned, 1_700_000_000, nil); err != nil {
		t.Fatal(err)
	}
	heat, mx := 949, 603
	for _, p := range []string{heat4k, heat1080, heatCut} {
		st.SetMatch(ctx, p, &heat, "path")
	}
	st.SetMatch(ctx, matrix, &mx, "path")
	rt, imdbH, imdbM, d := 170, "tt0113277", "tt0133093", "1995-12-15"
	st.UpsertTMDB(ctx, &tmdb.Detail{ID: 949, Title: "Heat", Runtime: &rt, IMDbID: &imdbH, ReleaseDate: &d,
		Genres: []tmdb.Named{{ID: 80, Name: "Crime"}}}, 1)
	d2 := "1999-03-31"
	st.UpsertTMDB(ctx, &tmdb.Detail{ID: 603, Title: "The Matrix", IMDbID: &imdbM, ReleaseDate: &d2,
		Genres: []tmdb.Named{{ID: 28, Name: "Action"}, {ID: 80, Name: "Crime"}}}, 1)
	st.ReplaceIMDbRatings(ctx, map[string]store.Rating{imdbH: {Rating: 8.3, Votes: 700000}, imdbM: {Rating: 8.7, Votes: 2000000}}, 1)
	w, h, c, br := 3840, 2160, "hevc", int64(60_000_000)
	hdr := "HDR10"
	st.SetProbe(ctx, heat4k, 60<<30, &probe.Info{Width: &w, Height: &h, VideoCodec: &c, Bitrate: &br, HDRFormat: &hdr,
		DolbyVision: true, AudioTracks: 1, AudioCodecs: []string{"truehd"}, AudioChannels: []int{8}, AudioLanguages: []string{"eng"}}, 2)
	w2, h2 := 1920, 1080
	st.SetProbe(ctx, heat1080, 10<<30, &probe.Info{Width: &w2, Height: &h2, VideoCodec: &c}, 2)
	parent := heat4k
	st.ReconcileSubtitles(ctx, []store.Subtitle{{RelPath: "Heat (1995) {tmdb-949}/Subs/x.en.srt", MovieRelPath: &parent, Filename: "x.en.srt", Format: "srt"}}, nil)
	st.ReconcileExtras(ctx, []store.Extra{{RelPath: "Heat (1995) {tmdb-949}/Extras/doc.mkv", ParentMovieRelPath: &parent, Category: "Extras", Filename: "doc.mkv", Size: 5}}, 3, nil)

	fs := &fakeScanner{}
	web := fstest.MapFS{
		"index.html": {Data: []byte(`<script src="js/app.js?v=__VERSION__"></script>`)},
		"js/app.js":  {Data: []byte("export {}")},
		"app.css":    {Data: []byte("body{}")},
	}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	prefs, err := settings.Open(ctx, st, settings.Seeds{settings.KeyTMDBAPIKey: "seededkey0123"}, quiet)
	if err != nil {
		t.Fatal(err)
	}
	return New(st, fs, Options{LibraryRoot: "/library", Version: "v1.2.3", Web: web, Settings: prefs, Log: quiet}), fs
}

func do(t *testing.T, s *Server, method, url, body string, out any) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatalf("%s %s: %v (%s)", method, url, err, rec.Body.String())
		}
	}
	return rec
}

func TestStatus(t *testing.T) {
	s, _ := seed(t)
	var st map[string]any
	rec := do(t, s, "GET", "/api/status", "", &st)
	if rec.Code != 200 || st["movieCount"] != 4.0 || st["fileCount"] != 5.0 || st["unmatchedCount"] != 1.0 ||
		st["version"] != "v1.2.3" || st["tmdbConfigured"] != true || st["lastScanAt"] != nil || st["imdbUpdatedAt"] == nil {
		t.Errorf("%d %v", rec.Code, st)
	}
	if p := st["probe"].(map[string]any); p["done"] != 2.0 || p["total"] != 5.0 {
		t.Errorf("probe %v", p)
	}
}

func TestListSortFilter(t *testing.T) {
	s, _ := seed(t)
	var list []summary
	do(t, s, "GET", "/api/movies", "", &list)
	if len(list) != 4 || list[0].ID != "t949" || list[0].FileCount != 2 || list[0].QualityVariantCount != 2 ||
		*list[0].BestType != "4K UHD Remux" || *list[0].Resolution != "2160p" || *list[0].VideoCodec != "HEVC" ||
		!list[0].DolbyVision || list[0].HDRFormats[0] != "HDR10" || *list[0].IMDbRating != 8.3 || *list[0].Runtime != 170 ||
		list[0].FirstRelPath != heat4k || list[0].PartCount != 0 || list[0].AddedAt == nil {
		t.Fatalf("%+v", list[0])
	}
	cutID := "t949." + base64.RawURLEncoding.EncodeToString([]byte("director's cut"))
	if list[1].ID != "t603" || list[2].ID != cutID || *list[2].Edition != "Director's Cut" {
		t.Errorf("order %s %s", list[1].ID, list[2].ID)
	}
	if list[3].TMDBID != nil || list[3].Title != "Random Home Video" || *list[3].Year != 2019 {
		t.Errorf("unmatched row %+v", list[3])
	}
	if got := list[1].SearchText; !strings.HasPrefix(got, "the matrix\n") || !strings.Contains(got, "\nthe matrix (1999) {tmdb-603}.mkv") {
		t.Errorf("matched searchText %q", got)
	}
	if got := list[3].SearchText; got != "random.home.video.2019.mkv\nrandom home video" {
		t.Errorf("unmatched searchText %q", got)
	}
	if got := list[0].SearchText; strings.Count(got, "\nheat\n") > 0 || strings.Count(got, "heat (1995) {tmdb-949}") != 2 {
		t.Errorf("multi-file searchText %q", got)
	}

	do(t, s, "GET", "/api/movies?sort=rating", "", &list)
	if list[0].ID != "t603" {
		t.Errorf("rating sort %s", list[0].ID)
	}
	do(t, s, "GET", "/api/movies?sort=title", "", &list)
	if list[0].Title != "Heat" || list[2].Title != "The Matrix" || list[3].Title != "Random Home Video" {
		t.Errorf("title sort %v %v %v", list[0].Title, list[2].Title, list[3].Title)
	}
	do(t, s, "GET", "/api/movies?q=matrix", "", &list)
	if len(list) != 1 || list[0].ID != "t603" {
		t.Errorf("q filter %+v", list)
	}
	do(t, s, "GET", "/api/movies?type=1080p%20Encode", "", &list)
	if len(list) != 1 || list[0].ID != "t949" {
		t.Errorf("type filter %+v", list)
	}
	do(t, s, "GET", "/api/movies?type=Unknown", "", &list)
	if len(list) != 3 {
		t.Errorf("unknown filter %d", len(list))
	}
	if rec := do(t, s, "GET", "/api/movies?sort=bogus", "", nil); rec.Code != 400 {
		t.Errorf("bogus sort %d", rec.Code)
	}
}

func TestDetailAndIDs(t *testing.T) {
	s, _ := seed(t)
	var d map[string]any
	if rec := do(t, s, "GET", "/api/movies/t949", "", &d); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	files := d["files"].([]any)
	f0 := files[0].(map[string]any)
	if len(files) != 2 || f0["relPath"] != heat4k || f0["audioSummary"] != "1 — English TrueHD 7.1" ||
		f0["bitrateLabel"] != "60.0 Mbps" || f0["qualityTag"] != "4K Remux" {
		t.Errorf("files %v", files)
	}
	tr := f0["audioTracks"].([]any)[0].(map[string]any)
	if tr["codec"] != "TrueHD" || tr["channels"] != "7.1" || tr["language"] != "eng" {
		t.Errorf("track %v", tr)
	}
	if len(d["subtitles"].([]any)) != 1 || len(d["extras"].([]any)) != 1 || d["releaseDate"] != "1995-12-15" {
		t.Errorf("detail %v", d)
	}

	var un []unmatched
	do(t, s, "GET", "/api/unmatched", "", &un)
	if len(un) != 1 || un[0].RelPath != loose || un[0].ID != "f"+base64.RawURLEncoding.EncodeToString([]byte(loose)) {
		t.Fatalf("%+v", un)
	}
	padded := "f" + base64.URLEncoding.EncodeToString([]byte(loose))
	for _, id := range []string{un[0].ID, padded} {
		if rec := do(t, s, "GET", "/api/movies/"+id, "", &d); rec.Code != 200 || d["tmdbId"] != nil {
			t.Errorf("%s: %d", id, rec.Code)
		}
	}
	for id, code := range map[string]int{"t1": 404, "tx": 400, "zzz": 400, "f!!": 400} {
		if rec := do(t, s, "GET", "/api/movies/"+id, "", nil); rec.Code != code {
			t.Errorf("%s: %d want %d", id, rec.Code, code)
		}
	}
}

func TestRating(t *testing.T) {
	s, _ := seed(t)
	var sum summary
	if rec := do(t, s, "POST", "/api/movies/t603/rating", `{"rating":4}`, &sum); rec.Code != 200 ||
		sum.PersonalRating == nil || *sum.PersonalRating != 4 {
		t.Fatalf("%d %+v", rec.Code, sum)
	}
	var list []summary
	do(t, s, "GET", "/api/movies?sort=myRating", "", &list)
	if len(list) == 0 || list[0].ID != "t603" {
		t.Errorf("myRating sort %+v", list)
	}
	do(t, s, "POST", "/api/movies/t603/rating", `{"rating":0}`, &sum)
	if sum.PersonalRating != nil {
		t.Errorf("cleared %+v", sum)
	}
	if rec := do(t, s, "POST", "/api/movies/t603/rating", `{"rating":6}`, nil); rec.Code != 400 {
		t.Errorf("rating 6: %d", rec.Code)
	}
	id := "f" + base64.RawURLEncoding.EncodeToString([]byte(loose))
	if rec := do(t, s, "POST", "/api/movies/"+id+"/rating", `{"rating":3}`, nil); rec.Code != 409 {
		t.Errorf("unmatched rating: %d", rec.Code)
	}
	if rec := do(t, s, "POST", "/api/movies/t603/watched", `{"watched":true}`, nil); rec.Code == 200 {
		t.Errorf("watched endpoint still answers")
	}
	if rec := do(t, s, "GET", "/api/movies?sort=watched", "", nil); rec.Code != 400 {
		t.Errorf("watched sort: %d", rec.Code)
	}
}

func TestScanInsightsAndStatic(t *testing.T) {
	s, fs := seed(t)
	var resp map[string]bool
	if rec := do(t, s, "POST", "/api/scan", "", &resp); rec.Code != 202 || !resp["scanning"] || fs.triggered != 1 {
		t.Errorf("scan %d %v", rec.Code, resp)
	}
	var in insights
	do(t, s, "GET", "/api/insights", "", &in)
	if len(in.IMDbHistogram) != 6 || in.IMDbHistogram[4].Label != "8–9" || in.IMDbHistogram[4].Count != 3 ||
		in.Genres[0].Label != "Crime" || in.Genres[0].Count != 3 || in.HDRCount != 1 ||
		in.Decades[0].Label != "1990s" || in.Decades[0].Count != 3 || in.Decades[1].Label != "2010s" {
		t.Errorf("%+v", in)
	}
	rec := do(t, s, "GET", "/", "", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "?v=v1.2.3") || rec.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("index %d %q %q", rec.Code, rec.Body.String(), rec.Header().Get("Cache-Control"))
	}
	rec = do(t, s, "GET", "/js/app.js?v=v1.2.3", "", nil)
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/javascript") ||
		!strings.Contains(rec.Header().Get("Cache-Control"), "max-age=31536000") {
		t.Errorf("asset %d %v", rec.Code, rec.Header())
	}
	req := httptest.NewRequest("GET", "/js/app.js", nil)
	req.Header.Set("If-None-Match", rec.Header().Get("ETag"))
	r304 := httptest.NewRecorder()
	s.Handler().ServeHTTP(r304, req)
	if r304.Code != http.StatusNotModified {
		t.Errorf("etag revalidation %d", r304.Code)
	}
	if r2 := do(t, s, "GET", "/missing.png", "", nil); r2.Code != 404 {
		t.Errorf("missing %d", r2.Code)
	}
	if r2 := do(t, s, "GET", "/api/nope", "", nil); r2.Code != 404 || !strings.Contains(r2.Body.String(), "error") {
		t.Errorf("api 404 %d", r2.Code)
	}
}
