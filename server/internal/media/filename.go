package media

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	tmdbTagRegex    = regexp.MustCompile(`\{[tT][mM][dD][bB]-(\d+)\}`)
	editionTagRegex = regexp.MustCompile(`(?i)\{edition-([^}]*)\}`)
	qualityTagRegex = regexp.MustCompile(`\[([^\]]+)\]`)
)

// TMDBIDFromName is TMDBService.tmdbID(fromPath:) — the basename only.
func TMDBIDFromName(name string) *int {
	m := tmdbTagRegex.FindStringSubmatch(name)
	if m == nil {
		return nil
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return nil
	}
	return &n
}

// TMDBIDFromRelPath checks the filename, then each ancestor folder up to
// (not including) the library root. The Mac checks only the basename because
// its walk can see extras nested in a tagged wrapper; here extras and
// subtitles never reach this function, so a renamed wrapper around an
// unrenamed file is a legitimate signal.
func TMDBIDFromRelPath(relPath string) *int {
	parts := strings.Split(relPath, "/")
	for i := len(parts) - 1; i >= 0; i-- {
		if id := TMDBIDFromName(parts[i]); id != nil {
			return id
		}
	}
	return nil
}

// Edition extracts the `{edition-X}` label FilenameSanitizer.fileBasename
// writes; "" when absent or blank.
func Edition(filename string) string {
	m := editionTagRegex.FindStringSubmatch(TrimExt(filename))
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m[1])
}

// QualityTag extracts the `[qualityTag]` slot the renamer writes after the
// `{tmdb-N}` tag. Brackets before the tag (release-group prefixes like
// `[YIFY]`) are not quality tags.
func QualityTag(filename string) string {
	stem := TrimExt(filename)
	loc := tmdbTagRegex.FindStringIndex(stem)
	if loc == nil {
		return ""
	}
	m := qualityTagRegex.FindStringSubmatch(stem[loc[1]:])
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m[1])
}
