package media

import "testing"

func TestNormalizeTitle(t *testing.T) {
	eq(t, NormalizeTitle("Mr. & Mrs. Smith"), NormalizeTitle("Mr and Mrs Smith"))
	eq(t, NormalizeTitle("Mr. & Mrs. Smith"), "mr and mrs smith")
	eq(t, NormalizeTitle("Spider-Man: No_Way Home"), "spider man no way home")
}

func TestTitleRatio(t *testing.T) {
	eq(t, TitleRatio("The Matrix", "the matrix"), 1.0)
	eq(t, TitleRatio("Mr & Mrs Smith", "Mr. and Mrs. Smith"), 1.0)
	if TitleRatio("Wall-E", "WallE") < 0.80 {
		t.Error("Wall-E below threshold")
	}
	if TitleRatio("The Lord of the Rings", "Lord of the Rings") >= 1.0 {
		t.Error("LOTR should be < 1")
	}
	if TitleRatio("Cat", "Dog") >= 0.80 {
		t.Error("Cat/Dog above threshold")
	}
	eq(t, TitleRatio("", "Something"), 0.0)
}

func confident(filename, title string, year *int, candTitle string, candYear *string) bool {
	display := title
	if year != nil {
		display = ParsedTitle{Title: title, Year: year}.DisplayName()
	}
	if filename == "" {
		filename = "movie.mkv"
	}
	return IsConfidentMatch(filename, title, year, display, candTitle, candYear)
}

func TestConfidentMatch(t *testing.T) {
	y := func(v int) *int { return &v }
	cy := func(v string) *string { return &v }
	eq(t, confident("", "Heat", y(1995), "Heat", cy("1995")), true)
	eq(t, confident("", "Mr & Mrs Smith", y(2005), "Mr. and Mrs. Smith", cy("2005")), true)
	eq(t, confident("", "Outtakes", nil, "Outtakes", nil), false)
	eq(t, confident("", "Outtakes", nil, "Outtakes", cy("2012")), false)
	eq(t, confident("", "Heat", y(1995), "Heat", nil), false)
	eq(t, confident("", "Heat", y(1995), "Heat", cy("1972")), false)
	eq(t, confident("the.deer.hunter.1978.2160p.uhd.bluray.x265-iamable-sample.mkv", "The Deer Hunter", y(1978), "The Deer Hunter", cy("1978")), false)
	eq(t, confident("SAMPLE.mkv", "The Deer Hunter", y(1978), "The Deer Hunter", cy("1978")), false)
}

func TestSampleFolderIsNotCataloged(t *testing.T) {
	eq(t, IsUnderExtrasFolder("Release.Name/Sample/release.name-sample.mkv"), true)
	eq(t, IsUnderExtrasFolder("Release.Name/release.name.mkv"), false)
}

func TestExtrasFolderRules(t *testing.T) {
	for _, f := range []string{"Featurettes", "Trailers", "Behind The Scenes", "Deleted Scenes", "Extras", "extras", "FEATURETTES"} {
		if !IsUnderExtrasFolder("Some Movie/" + f + "/extra.mkv") {
			t.Errorf("%s should be extras", f)
		}
	}
	eq(t, IsUnderExtrasFolder("The Others (2001) {tmdb-1}/The Others (2001) {tmdb-1}.mkv"), false)
	eq(t, ExtrasCategory("Heat (1995)/extras/featurettes/doc.mkv"), "Featurettes")
	eq(t, ExtrasCategory("Heat/Other/making-of.mkv"), "Other")
	eq(t, ExtrasCategory("Heat/Behind the scenes/x.mkv"), "Behind The Scenes")
}
