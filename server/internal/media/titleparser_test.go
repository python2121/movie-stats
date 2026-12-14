package media

import "testing"

func intOrNil(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestTitleParserStandard(t *testing.T) {
	for _, c := range []struct {
		file, title string
		year        int
	}{
		{"The.Matrix.1999.1080p.BluRay.x264.mkv", "The Matrix", 1999},
		{"Inception 2010 2160p UHD Remux.mkv", "Inception", 2010},
		{"Blade.Runner.2049.2017.mkv", "Blade Runner 2049", 2017},
	} {
		p := ParseTitle(c.file)
		if p.Title != c.title || intOrNil(p.Year) != c.year {
			t.Errorf("%s: got %q %v", c.file, p.Title, intOrNil(p.Year))
		}
	}
}

func TestTitleStartingWithYear(t *testing.T) {
	p := ParseTitle("2001.A.Space.Odyssey.1968.mkv")
	eq(t, p.Title, "2001 A Space Odyssey")
	eq(t, intOrNil(p.Year), any(1968))
}

func TestSoleLeadingYearIsNotAYear(t *testing.T) {
	p := ParseTitle("2001 A Space Odyssey.mkv")
	eq(t, intOrNil(p.Year), nil)
	eq(t, p.Title, "2001 A Space Odyssey")
}

func TestCommaInTitle(t *testing.T) {
	p := ParseTitle("Honey, I Shrunk The Kids 1989.mkv")
	eq(t, p.Title, "Honey, I Shrunk The Kids")
	eq(t, intOrNil(p.Year), any(1989))
}

func TestNoYearStopsAtQualityMarker(t *testing.T) {
	p := ParseTitle("Demolition.Man.BluRay.1080p.x264.mkv")
	eq(t, p.Title, "Demolition Man")
	eq(t, intOrNil(p.Year), nil)
}

func TestStripsLeadingTags(t *testing.T) {
	p := ParseTitle("[YIFY] The Italian Job 2003.mp4")
	eq(t, p.Title, "The Italian Job")
	eq(t, intOrNil(p.Year), any(2003))
}

func TestGluedYearsAreNotYears(t *testing.T) {
	for _, f := range []string{"Edge2020.The.Movie.mkv", "Movie.1980s.Nostalgia.mkv"} {
		if p := ParseTitle(f); p.Year != nil {
			t.Errorf("%s: year %d", f, *p.Year)
		}
	}
}

func TestPartNumbers(t *testing.T) {
	for _, c := range []struct {
		file, title string
		year, part  int
	}{
		{"Kill.Bill.2003.cd1.avi", "Kill Bill", 2003, 1},
		{"The.Movie.2011.part2.mkv", "The Movie", 2011, 2},
		{"Some Film disc 3 2009.mkv", "Some Film", 2009, 3},
	} {
		p := ParseTitle(c.file)
		if p.Title != c.title || intOrNil(p.Year) != c.year || intOrNil(p.PartNumber) != c.part {
			t.Errorf("%s: got %q %v %v", c.file, p.Title, intOrNil(p.Year), intOrNil(p.PartNumber))
		}
	}
}

func TestLiteralPartInTitle(t *testing.T) {
	p := ParseTitle("Harry Potter and the Deathly Hallows Part 1 2010.mkv")
	eq(t, intOrNil(p.PartNumber), any(1))
	eq(t, intOrNil(p.Year), any(2010))
	eq(t, p.Title, "Harry Potter and the Deathly Hallows")
}

func TestTitleOverrides(t *testing.T) {
	for _, c := range []struct {
		file, title string
		year        int
	}{
		{"4k77_NoDNR_v1.4.qsv.mkv", "4k77 Star Wars A New Hope Original Print Scan", 1977},
		{"4k80_v1.0.qsv.mkv", "4k80 Star Wars Empire Strikes Back Original Print Scan", 1980},
		{"4k83_v2.0.qsv.mkv", "4k83 Star Wars Return of the Jedi Original Print Scan", 1983},
	} {
		p := ParseTitle(c.file)
		if p.Title != c.title || intOrNil(p.Year) != c.year || p.PartNumber != nil {
			t.Errorf("%s: got %q %v", c.file, p.Title, intOrNil(p.Year))
		}
	}
}

func TestDisplayName(t *testing.T) {
	y := 2000
	eq(t, ParsedTitle{Title: "X", Year: &y}.DisplayName(), "X (2000)")
	eq(t, ParsedTitle{Title: "X"}.DisplayName(), "X")
}

func TestPartRegexEdges(t *testing.T) {
	// Three digits fail the lookahead; the token isn't a part.
	eq(t, intOrNil(ParseTitle("Movie.part123.mkv").PartNumber), nil)
	eq(t, intOrNil(ParseTitle("cd2.mkv").PartNumber), any(2))
	eq(t, intOrNil(ParseTitle("Movie-Disk-12.mkv").PartNumber), any(12))
	eq(t, intOrNil(ParseTitle("Departure.mkv").PartNumber), nil)
}
