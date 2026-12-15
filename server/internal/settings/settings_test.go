package settings

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/python2121/movie-stats/server/internal/store"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func openStore(t *testing.T) (*store.Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "m.sqlite")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st, path
}

func TestDefaultsWithNothingSet(t *testing.T) {
	st, _ := openStore(t)
	svc, err := Open(context.Background(), st, nil, quiet)
	if err != nil {
		t.Fatal(err)
	}
	if svc.Get() != Defaults {
		t.Errorf("%+v", svc.Get())
	}
}

func TestSeedsApplyOnlyWhenUnset(t *testing.T) {
	ctx := context.Background()
	st, path := openStore(t)
	seeds := Seeds{KeyTMDBAPIKey: " envkey ", KeyScanInterval: "30m", KeyProbeConcurrency: "99", KeyIMDbRefresh: "nope"}
	svc, err := Open(ctx, st, seeds, quiet)
	if err != nil {
		t.Fatal(err)
	}
	want := Defaults
	want.TMDBAPIKey, want.ScanInterval = "envkey", 30*time.Minute
	if svc.Get() != want {
		t.Fatalf("%+v", svc.Get())
	}

	empty := ""
	if _, _, err := svc.Update(ctx, Patch{TMDBAPIKey: &empty}); err != nil {
		t.Fatal(err)
	}
	st.Close()
	st2, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	svc2, err := Open(ctx, st2, seeds, quiet)
	if err != nil {
		t.Fatal(err)
	}
	if got := svc2.Get(); got.TMDBAPIKey != "" || got.ScanInterval != 30*time.Minute {
		t.Errorf("cleared key re-seeded or interval lost: %+v", got)
	}
}

func TestUpdatePersistsAndValidates(t *testing.T) {
	ctx := context.Background()
	st, _ := openStore(t)
	svc, _ := Open(ctx, st, nil, quiet)
	key, iv, ir, pc := "abcdef0123456789abcdef012345ab08", "3h", "2160h", 4
	before, after, err := svc.Update(ctx, Patch{TMDBAPIKey: &key, ScanInterval: &iv, IMDbRefresh: &ir, ProbeConcurrency: &pc})
	if err != nil || before != Defaults || after.TMDBAPIKey != key || after.ScanInterval != 3*time.Hour ||
		after.IMDbRefresh != 2160*time.Hour || after.ProbeConcurrency != 4 {
		t.Fatalf("%+v %+v %v", before, after, err)
	}
	stored, _ := st.Settings(ctx)
	if stored[KeyScanInterval] != "3h" || stored[KeyIMDbRefresh] != "2160h" || stored[KeyProbeConcurrency] != "4" || stored[KeyTMDBAPIKey] != key {
		t.Errorf("%v", stored)
	}
	reopened, _ := Open(ctx, st, nil, quiet)
	if reopened.Get() != after {
		t.Errorf("%+v", reopened.Get())
	}

	bad := []Patch{
		{ScanInterval: ptr("30s")}, {ScanInterval: ptr("soon")}, {IMDbRefresh: ptr("59m")},
		{ProbeConcurrency: ptr(0)}, {ProbeConcurrency: ptr(9)},
		{ScanInterval: ptr("2h"), ProbeConcurrency: ptr(9)},
	}
	for _, p := range bad {
		var ve *ValidationError
		if _, _, err := svc.Update(ctx, p); !errors.As(err, &ve) {
			t.Errorf("%+v accepted: %v", p, err)
		}
	}
	if svc.Get() != after {
		t.Errorf("a rejected patch changed settings: %+v", svc.Get())
	}
}

func TestFormatAndHint(t *testing.T) {
	for d, want := range map[time.Duration]string{time.Hour: "1h", 30 * time.Minute: "30m", 168 * time.Hour: "168h", 90 * time.Second: "1m30s"} {
		if got := FormatDuration(d); got != want {
			t.Errorf("%v → %s", d, got)
		}
	}
	if KeyHint("") != nil || *KeyHint("abcdef0123456789ab08") != "…ab08" || *KeyHint("short") != "…" {
		t.Error("hint")
	}
}

func ptr[T any](v T) *T { return &v }
