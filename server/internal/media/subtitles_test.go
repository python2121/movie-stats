package media

import "testing"

func TestSubtitleExtensions(t *testing.T) {
	for ext, want := range map[string]bool{"srt": true, "SRT": true, "ass": true, "idx": true, "sub": true, "sup": true, "mkv": false, "txt": false} {
		if IsSubtitleExtension(ext) != want {
			t.Errorf("%s: want %v", ext, want)
		}
	}
}

func TestSubtitleFolderAliases(t *testing.T) {
	for name, want := range map[string]bool{
		"Subs": true, "subtitles": true, "s": true,
		"Subtitles Eng [SubRip - MicroDVD]": true, "Subtitle,info": true,
		"Subway": false, "Some": false, "Movie": false,
	} {
		if IsSubtitleFolderAlias(name) != want {
			t.Errorf("%s: want %v", name, want)
		}
	}
}

func TestParseSubtitle(t *testing.T) {
	eq(t, ParseSubtitle("Movie.eng.srt"), SubtitleInfo{Lang: "en"})
	eq(t, ParseSubtitle("Movie.en.forced.srt").Forced, true)
	eq(t, ParseSubtitle("Movie.en.sdh.srt").SDH, true)
	for _, f := range []string{"Movie.Hearing.Impaired.eng.srt", "Movie.Hearing_Impaired.eng.srt", "Movie.Hearing-Impaired.eng.srt"} {
		if !ParseSubtitle(f).SDH {
			t.Errorf("%s: want SDH", f)
		}
	}
	hi := ParseSubtitle("Movie.hi.srt")
	eq(t, hi.SDH, false)
	eq(t, hi.Lang, "")
	d := ParseSubtitle("Movie.commentary.eng.srt")
	eq(t, d.Descriptor, "commentary")
	eq(t, d.Lang, "en")
}

func TestComposeSubtitle(t *testing.T) {
	eq(t, ComposeSubtitle("M", "en", false, false, "", nil, "srt"), "M.en.srt")
	eq(t, ComposeSubtitle("M", "en", true, true, "commentary", nil, "srt"), "M.en.commentary.sdh.forced.srt")
	eq(t, ComposeSubtitle("M", "", false, false, "", nil, "srt"), "M.srt")
	two := 2
	eq(t, ComposeSubtitle("M", "en", false, false, "", &two, "srt"), "M.en.2.srt")
	eq(t, ComposeSubtitle("M", "en", false, false, "", nil, ""), "M.en")
}

func TestExtractNumericSuffix(t *testing.T) {
	for f, want := range map[string]any{"Movie.en.2.srt": 2, "Movie.en.10.srt": 10, "Movie.en.srt": nil, "Movie.en.1.srt": nil} {
		eq(t, intOrNil(ExtractNumericSuffix(f)), want)
	}
}

func TestSubtitleRoundTrip(t *testing.T) {
	p := ParseSubtitle("Some.Release.commentary.eng.forced.srt")
	eq(t, ComposeSubtitle("Movie (2000) {tmdb-1}", p.Lang, p.Forced, p.SDH, p.Descriptor, nil, "srt"), "Movie (2000) {tmdb-1}.en.commentary.forced.srt")
}
