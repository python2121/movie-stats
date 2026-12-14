// Package rows ports MovieRow.build and MovieSortMode from
// Sources/MovieStatsCore/Models/MovieRow.swift: files collapse into one row
// per (tmdb id, edition), rows sort, and rank 1…N.
package rows

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/python2121/movie-stats/server/internal/media"
)

type SortMode string

const (
	SortSize     SortMode = "size"
	SortTitle    SortMode = "title"
	SortRating   SortMode = "rating"
	SortMyRating SortMode = "myRating"
	SortBitrate  SortMode = "bitrate"
	SortRuntime  SortMode = "runtime"
	SortYear     SortMode = "year"
	SortAdded    SortMode = "added"
	SortWatched  SortMode = "watched"
)

var SortModes = []SortMode{SortSize, SortTitle, SortRating, SortMyRating, SortBitrate, SortRuntime, SortYear, SortAdded, SortWatched}

func ParseSortMode(s string) (SortMode, bool) {
	if s == "" {
		return SortSize, true
	}
	for _, m := range SortModes {
		if string(m) == s {
			return m, true
		}
	}
	return "", false
}

// File is one on-disk movie plus the movie-level values (TMDB, IMDb, user
// state) the sorts read. Index points back into the caller's slice.
type File struct {
	Index          int
	Path           string
	Filename       string
	Size           int64
	TMDBID         *int
	Edition        string
	MovieType      *string
	PartNumber     *int
	HDRFormat      *string
	DolbyVision    bool
	Is10Bit        bool
	Bitrate        *int64
	DisplayTitle   string
	IMDbRating     *float64
	PersonalRating *int
	RuntimeMinutes *int
	EffectiveYear  *int
	FirstSeenAt    *float64
	WatchedAt      *float64
}

type Extra struct {
	Index        int
	Filename     string
	ParentTMDBID *int
}

type Row struct {
	Rank           int
	Representative File
	AllFiles       []File
	Extras         []Extra
}

func (r Row) ID() string       { return r.Representative.Path }
func (r Row) FileCount() int   { return len(r.AllFiles) }
func (r Row) Edition() string  { return r.Representative.Edition }
func (r Row) TotalSize() int64 { return sumSize(r.AllFiles) }

func sumSize(fs []File) int64 {
	var n int64
	for _, f := range fs {
		n += f.Size
	}
	return n
}

func (r Row) presentTypes() map[string]bool {
	p := map[string]bool{}
	for _, f := range r.AllFiles {
		if f.MovieType != nil && *f.MovieType != string(media.Unknown) {
			p[*f.MovieType] = true
		}
	}
	return p
}

// MovieTypes are the distinct probed buckets, best first; Unknown excluded.
func (r Row) MovieTypes() []string {
	p := r.presentTypes()
	out := []string{}
	for _, t := range media.AllMovieTypes {
		if p[string(t)] {
			out = append(out, string(t))
		}
	}
	return out
}

func (r Row) QualityVariantCount() int { return len(r.presentTypes()) }

func (r Row) BestMovieType() *string {
	if t := r.MovieTypes(); len(t) > 0 {
		return &t[0]
	}
	return nil
}

func (r Row) AnyDolbyVision() bool {
	for _, f := range r.AllFiles {
		if f.DolbyVision {
			return true
		}
	}
	return false
}

func (r Row) Any10Bit() bool {
	for _, f := range r.AllFiles {
		if f.Is10Bit {
			return true
		}
	}
	return false
}

func (r Row) HDRFormats() []string {
	set := map[string]bool{}
	for _, f := range r.AllFiles {
		if f.HDRFormat != nil {
			set[*f.HDRFormat] = true
		}
	}
	out := []string{}
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (r Row) PartNumbers() []int {
	set := map[int]bool{}
	for _, f := range r.AllFiles {
		if f.PartNumber != nil {
			set[*f.PartNumber] = true
		}
	}
	out := []int{}
	for k := range set {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

func (r Row) IsMultiPart() bool { return len(r.PartNumbers()) >= 2 }

func (r Row) BestQualityFiles() []File {
	best := r.BestMovieType()
	if best == nil {
		return r.AllFiles
	}
	var out []File
	for _, f := range r.AllFiles {
		if f.MovieType != nil && *f.MovieType == *best {
			out = append(out, f)
		}
	}
	return out
}

func (r Row) BestQualityTotalSize() int64 { return sumSize(r.BestQualityFiles()) }

// SortKey drops a leading English article, as MovieFile.sortTitle does.
func SortKey(display string) string {
	t := strings.ToLower(display)
	for _, a := range []string{"the ", "a ", "an "} {
		if strings.HasPrefix(t, a) {
			return t[len(a):]
		}
	}
	return t
}

func Build(files []File, extras []Extra, mode SortMode) []Row {
	groups := map[string][]File{}
	var order []string
	for _, f := range files {
		var key string
		if f.TMDBID != nil {
			key = "tmdb:" + strconv.Itoa(*f.TMDBID) + "|" + strings.ToLower(strings.TrimSpace(f.Edition))
		} else {
			key = "unmatched:" + f.Path
		}
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], f)
	}

	extrasByTMDB := map[int][]Extra{}
	for _, e := range extras {
		if e.ParentTMDBID != nil {
			extrasByTMDB[*e.ParentTMDBID] = append(extrasByTMDB[*e.ParentTMDBID], e)
		}
	}

	typeOrder := map[string]int{}
	for i, t := range media.AllMovieTypes {
		typeOrder[string(t)] = i
	}
	rank := func(f File) int {
		if f.MovieType != nil {
			if i, ok := typeOrder[*f.MovieType]; ok {
				return i
			}
		}
		return math.MaxInt
	}

	out := make([]Row, 0, len(order))
	for _, key := range order {
		fs := groups[key]
		rep := fs[0]
		for _, f := range fs[1:] {
			if f.Size > rep.Size {
				rep = f
			}
		}
		sorted := append([]File(nil), fs...)
		sort.SliceStable(sorted, func(i, j int) bool {
			a, b := sorted[i], sorted[j]
			if ra, rb := rank(a), rank(b); ra != rb {
				return ra < rb
			}
			switch {
			case a.PartNumber != nil && b.PartNumber != nil && *a.PartNumber != *b.PartNumber:
				return *a.PartNumber < *b.PartNumber
			case a.PartNumber == nil && b.PartNumber != nil:
				return false
			case a.PartNumber != nil && b.PartNumber == nil:
				return true
			}
			return a.Size > b.Size
		})
		var rowExtras []Extra
		if rep.TMDBID != nil {
			rowExtras = append(rowExtras, extrasByTMDB[*rep.TMDBID]...)
		}
		sort.SliceStable(rowExtras, func(i, j int) bool {
			return NaturalLess(rowExtras[i].Filename, rowExtras[j].Filename)
		})
		out = append(out, Row{Representative: rep, AllFiles: sorted, Extras: rowExtras})
	}

	sortRows(out, mode)
	for i := range out {
		out[i].Rank = i + 1
	}
	return out
}

func f64(p *float64, def float64) float64 {
	if p == nil {
		return def
	}
	return *p
}

func i64(p *int64, def int64) int64 {
	if p == nil {
		return def
	}
	return *p
}

func intv(p *int, def int) int {
	if p == nil {
		return def
	}
	return *p
}

func sortRows(rs []Row, mode SortMode) {
	size := func(i, j int) bool { return rs[i].BestQualityTotalSize() > rs[j].BestQualityTotalSize() }
	// distantPast stand-in for nil dates.
	const past = -math.MaxFloat64
	var less func(i, j int) bool
	switch mode {
	case SortTitle:
		less = func(i, j int) bool {
			return NaturalLess(SortKey(rs[i].Representative.DisplayTitle), SortKey(rs[j].Representative.DisplayTitle))
		}
	case SortRating:
		less = func(i, j int) bool {
			a, b := f64(rs[i].Representative.IMDbRating, -1), f64(rs[j].Representative.IMDbRating, -1)
			if a != b {
				return a > b
			}
			return size(i, j)
		}
	case SortMyRating:
		less = func(i, j int) bool {
			a, b := intv(rs[i].Representative.PersonalRating, 0), intv(rs[j].Representative.PersonalRating, 0)
			if a != b {
				return a > b
			}
			ai, bi := f64(rs[i].Representative.IMDbRating, -1), f64(rs[j].Representative.IMDbRating, -1)
			if ai != bi {
				return ai > bi
			}
			return size(i, j)
		}
	case SortBitrate:
		less = func(i, j int) bool {
			a, b := i64(rs[i].Representative.Bitrate, -1), i64(rs[j].Representative.Bitrate, -1)
			if a != b {
				return a > b
			}
			return size(i, j)
		}
	case SortRuntime:
		less = func(i, j int) bool {
			a, b := intv(rs[i].Representative.RuntimeMinutes, math.MaxInt), intv(rs[j].Representative.RuntimeMinutes, math.MaxInt)
			if a != b {
				return a < b
			}
			return size(i, j)
		}
	case SortYear:
		less = func(i, j int) bool {
			a, b := intv(rs[i].Representative.EffectiveYear, 0), intv(rs[j].Representative.EffectiveYear, 0)
			if a != b {
				return a > b
			}
			return size(i, j)
		}
	case SortAdded:
		less = func(i, j int) bool {
			return f64(rs[i].Representative.FirstSeenAt, past) > f64(rs[j].Representative.FirstSeenAt, past)
		}
	case SortWatched:
		less = func(i, j int) bool {
			a, b := f64(rs[i].Representative.WatchedAt, past), f64(rs[j].Representative.WatchedAt, past)
			if a != b {
				return a > b
			}
			return f64(rs[i].Representative.FirstSeenAt, past) > f64(rs[j].Representative.FirstSeenAt, past)
		}
	default:
		less = size
	}
	sort.SliceStable(rs, less)
}

// NaturalLess approximates localizedStandardCompare: case-insensitive, with
// digit runs compared by value ("Part 2" < "Part 10").
func NaturalLess(a, b string) bool { return naturalCompare(a, b) < 0 }

func naturalCompare(a, b string) int {
	for a != "" && b != "" {
		ra, sa := utf8.DecodeRuneInString(a)
		rb, sb := utf8.DecodeRuneInString(b)
		if unicode.IsDigit(ra) && unicode.IsDigit(rb) {
			da, db := digitRun(a), digitRun(b)
			na, nb := strings.TrimLeft(a[:da], "0"), strings.TrimLeft(b[:db], "0")
			if len(na) != len(nb) {
				return cmp(len(na), len(nb))
			}
			if na != nb {
				return strings.Compare(na, nb)
			}
			a, b = a[da:], b[db:]
			continue
		}
		la, lb := unicode.ToLower(ra), unicode.ToLower(rb)
		if la != lb {
			return cmp(int(la), int(lb))
		}
		a, b = a[sa:], b[sb:]
	}
	return cmp(len(a), len(b))
}

func digitRun(s string) int {
	i := 0
	for i < len(s) {
		r, n := utf8.DecodeRuneInString(s[i:])
		if !unicode.IsDigit(r) {
			break
		}
		i += n
	}
	return i
}

func cmp(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
