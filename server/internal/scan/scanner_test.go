package scan

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/python2121/movie-stats/server/internal/probe"
	"github.com/python2121/movie-stats/server/internal/store"
	"github.com/python2121/movie-stats/server/internal/tmdb"
)

type stubProber struct {
	calls atomic.Int32
	gate  chan struct{} // when set, every probe blocks until it is closed
}

func (p *stubProber) Probe(ctx context.Context, path string) (*probe.Info, error) {
	p.calls.Add(1)
	if p.gate != nil {
		<-p.gate
	}
	if strings.Contains(path, "broken") {
		return nil, errors.New("invalid data")
	}
	w, h, c := 3840, 2160, "hevc"
	return &probe.Info{Width: &w, Height: &h, VideoCodec: &c, VideoTracks: 1, AudioCodecs: []string{}, AudioChannels: []int{}, AudioLanguages: []string{}, SubtitleCodecs: []string{}, SubtitleLanguages: []string{}}, nil
}

type stubTMDB struct{ searches []string }

func (t *stubTMDB) Configured() bool { return true }
func (t *stubTMDB) Search(ctx context.Context, title string, year *int) ([]tmdb.SearchResult, error) {
	t.searches = append(t.searches, title)
	date := "1995-12-15"
	if title == "Heat" {
		return []tmdb.SearchResult{{ID: 949, Title: "Heat", ReleaseDate: &date}}, nil
	}
	return nil, nil
}
func (t *stubTMDB) Details(ctx context.Context, id int) (*tmdb.Detail, error) {
	imdb := "tt" + strings.Repeat("0", 3) + "1"
	return &tmdb.Detail{ID: id, Title: map[int]string{949: "Heat", 603: "The Matrix"}[id], IMDbID: &imdb}, nil
}

type stubIMDb struct{ calls int }

func (i *stubIMDb) Fetch(ctx context.Context, keep map[string]bool) (map[string]store.Rating, error) {
	i.calls++
	out := map[string]store.Rating{}
	for id := range keep {
		out[id] = store.Rating{Rating: 8.3, Votes: 1000}
	}
	return out, nil
}

func makeTree(t *testing.T, root string, files ...string) {
	t.Helper()
	for _, f := range files {
		p := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func setup(t *testing.T) (string, *store.Store, *Scanner, *stubProber, *stubTMDB, *stubIMDb) {
	dir := t.TempDir()
	root := filepath.Join(dir, "library")
	makeTree(t, root,
		"The Matrix (1999) {tmdb-603}/The Matrix (1999) {tmdb-603}.mkv",
		"The Matrix (1999) {tmdb-603}/Subs/The Matrix (1999) {tmdb-603}.en.srt",
		"The Matrix (1999) {tmdb-603}/Subs/The Matrix (1999) {tmdb-603}.fr.forced.srt",
		"The Matrix (1999) {tmdb-603}/Extras/Making Of.mkv",
		"The Matrix (1999) {tmdb-603}/Featurettes/Bullet Time.mkv",
		"Heat.1995.1080p.BluRay/Heat.1995.1080p.BluRay.mkv",
		"Heat.1995.1080p.BluRay/Heat.1995.1080p.BluRay-sample.mkv",
		"Heat.1995.1080p.BluRay/Sample/heat.sample.mkv",
		"Heat.1995.1080p.BluRay/@eaDir/Heat.mkv",
		"Loose.Unknown.Film.2003.mkv",
		"broken.2001.avi",
		".hidden/secret.mkv",
		"notes.txt",
	)
	st, err := store.Open(filepath.Join(dir, "data", "moviestats.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	p, tm, im := &stubProber{}, &stubTMDB{}, &stubIMDb{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	sc := New(st, p, tm, im, Options{Root: root, Tunables: Fixed(Tunables{Interval: time.Hour, ProbeConcurrency: 2, IMDbRefresh: 168 * time.Hour}), Log: log})
	return root, st, sc, p, tm, im
}

func TestScanOnceReconcilesTree(t *testing.T) {
	root, st, sc, p, tm, im := setup(t)
	ctx := context.Background()
	if err := sc.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}

	files, _ := st.Files(ctx)
	byPath := map[string]store.File{}
	var paths []string
	for _, f := range files {
		byPath[f.RelPath] = f
		paths = append(paths, f.RelPath)
	}
	want := []string{
		"Heat.1995.1080p.BluRay/Heat.1995.1080p.BluRay.mkv",
		"Loose.Unknown.Film.2003.mkv",
		"The Matrix (1999) {tmdb-603}/The Matrix (1999) {tmdb-603}.mkv",
		"broken.2001.avi",
	}
	sort.Strings(paths)
	if strings.Join(paths, "|") != strings.Join(want, "|") {
		t.Fatalf("files: %v", paths)
	}
	matrix := byPath[want[2]]
	if matrix.TMDBID == nil || *matrix.TMDBID != 603 || *matrix.MatchSource != "path" {
		t.Errorf("matrix match: %+v", matrix)
	}
	heat := byPath[want[0]]
	if heat.TMDBID == nil || *heat.TMDBID != 949 || *heat.MatchSource != "search" {
		t.Errorf("heat match: %+v", heat)
	}
	if loose := byPath[want[1]]; loose.TMDBID != nil || loose.SearchAttemptedAt == nil {
		t.Errorf("loose: %+v", loose)
	}
	if *matrix.MovieType != "4K Encode" || matrix.ProbedAt == nil {
		t.Errorf("probe: %+v", matrix)
	}
	if b := byPath[want[3]]; b.ProbeError == nil || b.ProbedAt == nil {
		t.Errorf("broken: %+v", b)
	}

	subs, _ := st.Subtitles(ctx)
	if len(subs) != 2 {
		t.Fatalf("subs: %+v", subs)
	}
	for _, s := range subs {
		if s.MovieRelPath == nil || *s.MovieRelPath != want[2] {
			t.Errorf("sub attribution: %+v", s)
		}
	}
	if subs[1].Language == nil || *subs[1].Language != "fr" || !subs[1].Forced {
		t.Errorf("fr sub: %+v", subs[1])
	}

	extras, _ := st.Extras(ctx)
	cats := map[string]string{}
	for _, e := range extras {
		cats[e.RelPath] = e.Category
		if e.ParentMovieRelPath == nil {
			t.Errorf("unattributed extra %s", e.RelPath)
		}
	}
	if len(extras) != 4 || cats["The Matrix (1999) {tmdb-603}/Featurettes/Bullet Time.mkv"] != "Featurettes" ||
		cats["Heat.1995.1080p.BluRay/Heat.1995.1080p.BluRay-sample.mkv"] != "Sample" ||
		cats["Heat.1995.1080p.BluRay/Sample/heat.sample.mkv"] != "Sample" {
		t.Errorf("extras: %v", cats)
	}
	for _, e := range extras {
		if strings.HasPrefix(e.RelPath, "The Matrix") && (e.ParentTMDBID == nil || *e.ParentTMDBID != 603) {
			t.Errorf("extra tmdb: %+v", e)
		}
	}

	movies, _ := st.Movies(ctx)
	if len(movies) != 2 || movies[949].Title != "Heat" {
		t.Errorf("tmdb: %+v", movies)
	}
	ratings, _ := st.Ratings(ctx)
	if len(ratings) != 1 || im.calls != 1 {
		t.Errorf("imdb: %+v calls %d", ratings, im.calls)
	}
	if last, ok, _ := st.Meta(ctx, MetaLastScanAt); !ok || last == "" {
		t.Error("last_scan_at not recorded")
	}

	// Second pass: nothing re-probed or re-searched, IMDb not re-downloaded.
	probes, searches := p.calls.Load(), len(tm.searches)
	if err := sc.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if p.calls.Load() != probes || len(tm.searches) != searches || im.calls != 1 {
		t.Errorf("second pass redid work: probes %d→%d searches %d→%d imdb %d", probes, p.calls.Load(), searches, len(tm.searches), im.calls)
	}

	// A changed file is re-probed; a deleted one is removed.
	os.WriteFile(filepath.Join(root, want[1]), []byte("longer"), 0o644)
	os.Remove(filepath.Join(root, want[3]))
	if err := sc.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if p.calls.Load() != probes+1 {
		t.Errorf("expected one re-probe, got %d", p.calls.Load()-probes)
	}
	if n, _ := st.FileCount(ctx); n != 3 {
		t.Errorf("file count %d", n)
	}
}

func TestEmptyWalkAborts(t *testing.T) {
	root, st, sc, _, _, _ := setup(t)
	ctx := context.Background()
	if err := sc.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(root)
	os.MkdirAll(root, 0o755)
	if err := sc.ScanOnce(ctx); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Fatalf("got %v", err)
	}
	if n, _ := st.FileCount(ctx); n != 4 {
		t.Errorf("library wiped: %d", n)
	}
	os.RemoveAll(root)
	if err := sc.ScanOnce(ctx); err == nil {
		t.Fatal("missing root accepted")
	}
}

// countingLog counts "scan finished" records: one per pass.
type countingLog struct {
	slog.Handler
	passes *atomic.Int32
}

func (c countingLog) Handle(ctx context.Context, r slog.Record) error {
	if r.Message == "scan finished" {
		c.passes.Add(1)
	}
	return nil
}

func TestRunCoalescesTriggers(t *testing.T) {
	_, st, sc, p, _, _ := setup(t)
	var passes atomic.Int32
	sc.log = slog.New(countingLog{slog.NewTextHandler(io.Discard, nil), &passes})
	p.gate = make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { sc.Run(ctx); close(done) }()
	wait := func(cond func() bool, what string) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for !cond() && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
		if !cond() {
			t.Fatal(what)
		}
	}
	// The first pass is now parked inside ffprobe; everything requested
	// meanwhile must fold into exactly one follow-up pass.
	wait(func() bool { return p.calls.Load() > 0 }, "first pass never reached the prober")
	for range 5 {
		sc.Trigger()
	}
	close(p.gate)
	wait(func() bool { return !sc.Status().Scanning }, "scan never settled")
	if got := passes.Load(); got != 2 {
		t.Errorf("5 triggers during a pass ran %d passes, want 2", got)
	}
	if n, _ := st.FileCount(context.Background()); n != 4 {
		t.Errorf("files %d", n)
	}
	cancel()
	<-done
}

type missingProber struct{}

func (missingProber) Probe(context.Context, string) (*probe.Info, error) {
	return nil, probe.ErrUnavailable
}

func TestMissingFFprobeStampsNothing(t *testing.T) {
	_, st, sc, _, _, _ := setup(t)
	sc.probe = missingProber{}
	ctx := context.Background()
	if err := sc.ScanOnce(ctx); !errors.Is(err, probe.ErrUnavailable) {
		t.Fatalf("got %v", err)
	}
	if done, total, _ := st.ProbeCounts(ctx); done != 0 || total != 4 {
		t.Errorf("probed %d of %d", done, total)
	}
}

func TestUnattributedExtraTakesWrapperID(t *testing.T) {
	root, st, sc, _, _, _ := setup(t)
	makeTree(t, root,
		"Heat (1995) {tmdb-949}/Heat (1995) {tmdb-949}.mkv",
		"Heat (1995) {tmdb-949}/Heat (1995) {tmdb-949} [720p].mkv",
		"Heat (1995) {tmdb-949}/Featurettes/Making Of.mkv")
	ctx := context.Background()
	if err := sc.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	extras, _ := st.Extras(ctx)
	for _, e := range extras {
		if e.RelPath == "Heat (1995) {tmdb-949}/Featurettes/Making Of.mkv" {
			if e.ParentMovieRelPath != nil || e.ParentTMDBID == nil || *e.ParentTMDBID != 949 {
				t.Errorf("extra: %+v", e)
			}
			return
		}
	}
	t.Fatal("extra not found")
}

func TestUnreadableSubfolderKeepsRows(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	root, st, sc, p, _, _ := setup(t)
	ctx := context.Background()
	if err := sc.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	const matrix = "The Matrix (1999) {tmdb-603}/The Matrix (1999) {tmdb-603}.mkv"
	snapshot := func() (store.File, int, int) {
		files, _ := st.Files(ctx)
		subs, _ := st.Subtitles(ctx)
		extras, _ := st.Extras(ctx)
		for _, f := range files {
			if f.RelPath == matrix {
				return f, len(subs), len(extras)
			}
		}
		t.Fatalf("matrix row gone: %+v", files)
		return store.File{}, 0, 0
	}
	before, subs, extras := snapshot()
	probes := p.calls.Load()

	dir := filepath.Join(root, "The Matrix (1999) {tmdb-603}")
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	if err := sc.ScanOnce(ctx); err != nil {
		t.Fatalf("scan with unreadable subfolder: %v", err)
	}
	after, subsAfter, extrasAfter := snapshot()
	if n, _ := st.FileCount(ctx); n != 4 || subsAfter != subs || extrasAfter != extras {
		t.Errorf("rows swept: files %d subs %d→%d extras %d→%d", n, subs, subsAfter, extras, extrasAfter)
	}
	if after.FirstSeenAt != before.FirstSeenAt || after.ProbedAt == nil || *after.ProbedAt != *before.ProbedAt || after.TMDBID == nil {
		t.Errorf("row lost state: before %+v after %+v", before, after)
	}

	os.Chmod(dir, 0o755)
	if err := sc.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if p.calls.Load() != probes {
		t.Errorf("re-probed after the folder came back: %d", p.calls.Load()-probes)
	}
	if restored, _, _ := snapshot(); restored.FirstSeenAt != before.FirstSeenAt {
		t.Errorf("first_seen_at changed: %v → %v", before.FirstSeenAt, restored.FirstSeenAt)
	}

	// A folder that is really gone is still swept, subtitles and extras included.
	os.RemoveAll(dir)
	if err := sc.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	files, _ := st.Files(ctx)
	subsNow, _ := st.Subtitles(ctx)
	extrasNow, _ := st.Extras(ctx)
	if len(files) != 3 || len(subsNow) != 0 || len(extrasNow) != 2 {
		t.Errorf("deleted folder not swept: files %d subs %d extras %d", len(files), len(subsNow), len(extrasNow))
	}
}

type concurrencyProber struct {
	stubProber
	inflight, peak atomic.Int32
}

func (p *concurrencyProber) Probe(ctx context.Context, path string) (*probe.Info, error) {
	n := p.inflight.Add(1)
	defer p.inflight.Add(-1)
	for {
		old := p.peak.Load()
		if n <= old || p.peak.CompareAndSwap(old, n) {
			break
		}
	}
	time.Sleep(50 * time.Millisecond)
	return p.stubProber.Probe(ctx, path)
}

func TestPassReadsCurrentTunables(t *testing.T) {
	root, _, sc, _, _, _ := setup(t)
	var mu sync.Mutex
	tun := Tunables{Interval: time.Hour, ProbeConcurrency: 1, IMDbRefresh: 168 * time.Hour}
	sc.opt.Tunables = func() Tunables { mu.Lock(); defer mu.Unlock(); return tun }
	cp := &concurrencyProber{}
	sc.probe = cp
	ctx := context.Background()
	if err := sc.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if got := cp.peak.Load(); got != 1 {
		t.Errorf("concurrency 1 peaked at %d", got)
	}

	mu.Lock()
	tun.ProbeConcurrency = 3
	mu.Unlock()
	cp.peak.Store(0)
	makeTree(t, root, "A.2001.mkv", "B.2002.mkv", "C.2003.mkv", "D.2004.mkv")
	if err := sc.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if got := cp.peak.Load(); got < 2 || got > 3 {
		t.Errorf("concurrency 3 peaked at %d", got)
	}
}

func TestRearmAppliesNewInterval(t *testing.T) {
	_, _, sc, _, _, _ := setup(t)
	var mu sync.Mutex
	interval := time.Hour
	sc.opt.Tunables = func() Tunables {
		mu.Lock()
		defer mu.Unlock()
		return Tunables{Interval: interval, ProbeConcurrency: 2, IMDbRefresh: 168 * time.Hour}
	}
	var passes atomic.Int32
	sc.log = slog.New(countingLog{slog.NewTextHandler(io.Discard, nil), &passes})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { sc.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	waitFor := func(n int32) bool {
		deadline := time.Now().Add(5 * time.Second)
		for passes.Load() < n && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
		return passes.Load() >= n
	}
	if !waitFor(1) {
		t.Fatal("startup pass never ran")
	}
	time.Sleep(100 * time.Millisecond)
	if passes.Load() != 1 {
		t.Fatalf("a 1h interval ran %d passes", passes.Load())
	}
	mu.Lock()
	interval = 20 * time.Millisecond
	mu.Unlock()
	sc.Rearm()
	if !waitFor(3) {
		t.Errorf("rearmed 20ms interval ran %d passes", passes.Load())
	}
}
