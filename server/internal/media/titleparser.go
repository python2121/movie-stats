package media

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Port of TitleParser.swift. Best-effort and deliberately quirk-for-quirk
// identical; RE2 has no lookaround, so the year and part patterns are
// hand-rolled matchers with the same semantics.

type ParsedTitle struct {
	Title      string
	Year       *int
	PartNumber *int
}

func (p ParsedTitle) DisplayName() string {
	if p.Year != nil {
		return p.Title + " (" + strconv.Itoa(*p.Year) + ")"
	}
	return p.Title
}

var leadingTagsRegex = regexp.MustCompile(`^(?:[\[\{][^\]\}]+[\]\}]\s*\.?\s*)+`)

var titleStopWords = map[string]bool{
	"bluray": true, "brrip": true, "webrip": true, "webdl": true, "web-dl": true, "hdtv": true, "hdrip": true,
	"dvdrip": true, "bdrip": true, "remux": true,
	"x264": true, "x265": true, "h264": true, "h265": true, "hevc": true, "av1": true, "vp9": true, "xvid": true, "divx": true,
	"720p": true, "1080p": true, "2160p": true, "4k": true, "uhd": true,
}

var titleOverrides = []struct {
	prefix, title string
	year          int
}{
	{"4k77", "4k77 Star Wars A New Hope Original Print Scan", 1977},
	{"4k80", "4k80 Star Wars Empire Strikes Back Original Print Scan", 1980},
	{"4k83", "4k83 Star Wars Return of the Jedi Original Print Scan", 1983},
}

func ParseTitle(filename string) ParsedTitle {
	base := TrimExt(filename)
	lower := strings.ToLower(base)
	for _, o := range titleOverrides {
		if strings.HasPrefix(lower, o.prefix) {
			y := o.year
			return ParsedTitle{Title: o.title, Year: &y}
		}
	}

	stripped := stripLeadingTags(base)
	part := extractPartNumber(stripped)

	if loc, year, ok := lastYear(stripped); ok {
		return ParsedTitle{Title: cleanTitle(stripPartToken(stripped[:loc])), Year: &year, PartNumber: part}
	}
	return ParsedTitle{Title: cleanTitle(stopAtQualityMarker(stripPartToken(stripped))), PartNumber: part}
}

func isLetterOrDigit(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// lastYear finds the last `(?<![\p{L}\d])(19|20)\d{2}(?![\p{L}\d])` match
// not at position 0, returning its byte offset.
func lastYear(s string) (int, int, bool) {
	runes := []rune(s)
	offsets := make([]int, len(runes)+1)
	o := 0
	for i, r := range runes {
		offsets[i] = o
		o += len(string(r))
	}
	offsets[len(runes)] = o
	found, foundYear, ok := 0, 0, false
	for i := 0; i+4 <= len(runes); i++ {
		w := runes[i : i+4]
		if !(w[0] == '1' && w[1] == '9' || w[0] == '2' && w[1] == '0') || !isASCIIDigit(w[2]) || !isASCIIDigit(w[3]) {
			continue
		}
		if i > 0 && isLetterOrDigit(runes[i-1]) {
			continue
		}
		if i+4 < len(runes) && isLetterOrDigit(runes[i+4]) {
			continue
		}
		if i > 0 {
			y, _ := strconv.Atoi(string(w))
			found, foundYear, ok = offsets[i], y, true
		}
		i += 3
	}
	return found, foundYear, ok
}

func isASCIIDigit(r rune) bool { return r >= '0' && r <= '9' }

var partKeywords = []string{"cd", "disc", "disk", "pt", "part", "dvd"}

func isPartSep(b byte) bool { return b == ' ' || b == '.' || b == '_' || b == '-' }

// matchPart emulates
// `(?i)(?:^|[ ._-])(?:cd|disc|disk|pt|part|dvd)[ -]?(\d{1,2})(?=[ ._-]|$)`
// starting at byte p, with the backtracking order NSRegularExpression uses.
// Returns the match end and the digits' range.
func matchPart(s string, p int) (end, ds, de int, ok bool) {
	var starts []int
	if p == 0 {
		starts = append(starts, 0)
	}
	if p < len(s) && isPartSep(s[p]) {
		starts = append(starts, p+1)
	}
	for _, k := range starts {
		for _, kw := range partKeywords {
			if k+len(kw) > len(s) || !strings.EqualFold(s[k:k+len(kw)], kw) {
				continue
			}
			after := k + len(kw)
			var gaps []int
			if after < len(s) && (s[after] == ' ' || s[after] == '-') {
				gaps = append(gaps, after+1)
			}
			gaps = append(gaps, after)
			for _, g := range gaps {
				for n := 2; n >= 1; n-- {
					if g+n > len(s) {
						continue
					}
					digits := true
					for i := g; i < g+n; i++ {
						if s[i] < '0' || s[i] > '9' {
							digits = false
						}
					}
					if !digits {
						continue
					}
					if g+n == len(s) || isPartSep(s[g+n]) {
						return g + n, g, g + n, true
					}
				}
			}
		}
	}
	return 0, 0, 0, false
}

func firstPart(s string) (start, end, ds, de int, ok bool) {
	for p := 0; p <= len(s); p++ {
		if e, a, b, found := matchPart(s, p); found {
			return p, e, a, b, true
		}
	}
	return 0, 0, 0, 0, false
}

func extractPartNumber(s string) *int {
	_, _, ds, de, ok := firstPart(s)
	if !ok {
		return nil
	}
	n, err := strconv.Atoi(s[ds:de])
	if err != nil {
		return nil
	}
	return &n
}

func stripPartToken(s string) string {
	start, end, _, _, ok := firstPart(s)
	if !ok {
		return s
	}
	return s[:start] + " " + s[end:]
}

func stripLeadingTags(s string) string {
	if loc := leadingTagsRegex.FindStringIndex(s); loc != nil {
		return s[loc[1]:]
	}
	return s
}

func stopAtQualityMarker(s string) string {
	tokens := strings.FieldsFunc(s, func(r rune) bool { return r == '.' || r == '-' || r == '_' || r == ' ' })
	var kept []string
	for _, t := range tokens {
		if titleStopWords[strings.ToLower(t)] {
			break
		}
		kept = append(kept, t)
	}
	return strings.Join(kept, " ")
}

func cleanTitle(raw string) string {
	s := strings.ReplaceAll(raw, ".", " ")
	s = strings.ReplaceAll(s, "_", " ")
	s = strings.Join(strings.Fields(s), " ")
	return strings.TrimRight(s, " ,-([{")
}
