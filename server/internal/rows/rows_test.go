package rows

import (
	"path"
	"reflect"
	"testing"

	"github.com/python2121/movie-stats/server/internal/media"
)

func file(p string, size int64, tmdb int, edition string, typ media.MovieType, part int, rating float64) File {
	f := File{Path: p, Filename: path.Base(p), Size: size, Edition: edition, DisplayTitle: path.Base(p)}
	if tmdb != 0 {
		f.TMDBID = &tmdb
	}
	if typ != "" {
		s := string(typ)
		f.MovieType = &s
	}
	if part != 0 {
		f.PartNumber = &part
	}
	if rating != 0 {
		f.IMDbRating = &rating
	}
	return f
}

func ids(rs []Row) []string {
	out := []string{}
	for _, r := range rs {
		out = append(out, r.ID())
	}
	return out
}

func TestGroupsByTMDBAndEdition(t *testing.T) {
	rs := Build([]File{
		file("/a-4k.mkv", 60, 1, "", media.UHDRemux, 0, 0),
		file("/a-1080.mkv", 20, 1, "", media.FullHDEncode, 0, 0),
		file("/a-cut.mkv", 30, 1, "Director's Cut", "", 0, 0),
		file("/b.mkv", 10, 2, "", "", 0, 0),
		file("/loose.mkv", 5, 0, "", "", 0, 0),
	}, nil, SortSize)
	if got := ids(rs); !reflect.DeepEqual(got, []string{"/a-4k.mkv", "/a-cut.mkv", "/b.mkv", "/loose.mkv"}) {
		t.Fatalf("ids %v", got)
	}
	if rs[0].FileCount() != 2 || !reflect.DeepEqual(rs[0].MovieTypes(), []string{string(media.UHDRemux), string(media.FullHDEncode)}) ||
		rs[0].BestQualityTotalSize() != 60 || rs[0].TotalSize() != 80 {
		t.Errorf("row0 %+v", rs[0])
	}
	for i, r := range rs {
		if r.Rank != i+1 {
			t.Errorf("rank %d", r.Rank)
		}
	}
}

func TestMultiPartSizeSort(t *testing.T) {
	rs := Build([]File{
		file("/big.mkv", 45, 9, "", media.BluRayRemux, 0, 0),
		file("/two-cd2.mkv", 25, 7, "", media.BluRayRemux, 2, 0),
		file("/two-cd1.mkv", 30, 7, "", media.BluRayRemux, 1, 0),
	}, nil, SortSize)
	r := rs[0]
	if *r.Representative.TMDBID != 7 || !r.IsMultiPart() || !reflect.DeepEqual(r.PartNumbers(), []int{1, 2}) ||
		*r.AllFiles[0].PartNumber != 1 || *r.AllFiles[1].PartNumber != 2 || r.BestQualityTotalSize() != 55 {
		t.Errorf("%+v", r)
	}
	if r.QualityVariantCount() != 1 || *r.BestMovieType() != string(media.BluRayRemux) {
		t.Errorf("variants")
	}
}

func TestExtrasAttribution(t *testing.T) {
	one := 1
	extras := []Extra{{Filename: "z.mkv", ParentTMDBID: &one}, {Filename: "a.mkv", ParentTMDBID: &one}, {Filename: "n.mkv"}}
	rs := Build([]File{file("/x.mkv", 10, 1, "", "", 0, 0), file("/x-cut.mkv", 5, 1, "Cut", "", 0, 0)}, extras, SortTitle)
	for _, r := range rs {
		if len(r.Extras) != 2 || r.Extras[0].Filename != "a.mkv" || r.Extras[1].Filename != "z.mkv" {
			t.Errorf("%+v", r.Extras)
		}
	}
}

func TestRatingSort(t *testing.T) {
	rs := Build([]File{
		file("/unrated.mkv", 99, 1, "", "", 0, 0),
		file("/eight.mkv", 1, 2, "", "", 0, 8),
		file("/nine-small.mkv", 1, 3, "", "", 0, 9),
		file("/nine-big.mkv", 2, 4, "", "", 0, 9),
	}, nil, SortRating)
	if got := ids(rs); !reflect.DeepEqual(got, []string{"/nine-big.mkv", "/nine-small.mkv", "/eight.mkv", "/unrated.mkv"}) {
		t.Errorf("%v", got)
	}
}

func TestTitleSortIgnoresArticlesAndNumbers(t *testing.T) {
	fs := []File{file("/1", 1, 1, "", "", 0, 0), file("/2", 1, 2, "", "", 0, 0), file("/3", 1, 3, "", "", 0, 0)}
	fs[0].DisplayTitle, fs[1].DisplayTitle, fs[2].DisplayTitle = "The Matrix (1999)", "Alien (1979)", "Part 10"
	f4 := file("/4", 1, 4, "", "", 0, 0)
	f4.DisplayTitle = "part 2"
	rs := Build(append(fs, f4), nil, SortTitle)
	if got := ids(rs); !reflect.DeepEqual(got, []string{"/2", "/1", "/4", "/3"}) {
		t.Errorf("%v", got)
	}
}

func TestSortModes(t *testing.T) {
	for _, m := range SortModes {
		if got, ok := ParseSortMode(string(m)); !ok || got != m {
			t.Errorf("%s", m)
		}
	}
	if m, ok := ParseSortMode(""); !ok || m != SortSize {
		t.Error("default")
	}
	if _, ok := ParseSortMode("bogus"); ok {
		t.Error("bogus accepted")
	}
}
