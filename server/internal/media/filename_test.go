package media

import "testing"

func TestTMDBIDFromName(t *testing.T) {
	eq(t, intOrNil(TMDBIDFromName("Heat (1995) {tmdb-949}.mkv")), any(949))
	eq(t, intOrNil(TMDBIDFromName("Heat (1995) {TMDB-949}.mkv")), any(949))
	eq(t, intOrNil(TMDBIDFromName("Heat.1995.mkv")), nil)
}

func TestTMDBIDFromRelPath(t *testing.T) {
	eq(t, intOrNil(TMDBIDFromRelPath("Heat (1995) {tmdb-949}/heat.1995.mkv")), any(949))
	eq(t, intOrNil(TMDBIDFromRelPath("A {tmdb-1}/B {tmdb-2}/c.mkv")), any(2))
	eq(t, intOrNil(TMDBIDFromRelPath("A {tmdb-1}/c {tmdb-3}.mkv")), any(3))
	eq(t, intOrNil(TMDBIDFromRelPath("loose.mkv")), nil)
}

func TestEditionAndQualityTag(t *testing.T) {
	f := "The Matrix (1999) {tmdb-603} {edition-Director's Cut} [4K Remux] - pt1.mkv"
	eq(t, Edition(f), "Director's Cut")
	eq(t, QualityTag(f), "4K Remux")
	eq(t, intOrNil(ParseTitle(f).PartNumber), any(1))
	eq(t, Edition("Heat (1995) {tmdb-949}.mkv"), "")
	eq(t, QualityTag("[YIFY] Heat 1995.mkv"), "")
	eq(t, QualityTag("Heat (1995) {tmdb-949} [Remux].mkv"), "Remux")
}
