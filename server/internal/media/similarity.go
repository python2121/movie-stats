package media

import (
	"strconv"
	"strings"
	"unicode"
)

// Port of TitleSimilarity and MatcherModel.Row.isConfidentMatch
// (Sources/MovieStats/MatcherModel.swift).

const FuzzyTitleThreshold = 0.80

func NormalizeTitle(s string) string {
	lower := strings.ToLower(strings.ReplaceAll(s, "&", " and "))
	var b strings.Builder
	prevSpace := false
	for _, r := range lower {
		switch {
		case unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsNumber(r):
			b.WriteRune(r)
			prevSpace = false
		case unicode.IsSpace(r) || r == '-' || r == '_':
			if !prevSpace && b.Len() > 0 {
				b.WriteByte(' ')
				prevSpace = true
			}
		}
	}
	return strings.TrimSpace(b.String())
}

// TitleRatio is the normalized Levenshtein similarity in [0, 1].
func TitleRatio(a, b string) float64 {
	l, r := NormalizeTitle(a), NormalizeTitle(b)
	if l == r {
		return 1
	}
	lc, rc := []rune(l), []rune(r)
	n, m := len(lc), len(rc)
	if n == 0 || m == 0 {
		return 0
	}
	prev := make([]int, m+1)
	curr := make([]int, m+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= n; i++ {
		curr[0] = i
		for j := 1; j <= m; j++ {
			cost := 1
			if lc[i-1] == rc[j-1] {
				cost = 0
			}
			curr[j] = min(curr[j-1]+1, prev[j]+1, prev[j-1]+cost)
		}
		prev, curr = curr, prev
	}
	return 1 - float64(prev[m])/float64(max(n, m))
}

// IsConfidentMatch: exact "Title (Year)" or same year + ratio ≥ 0.80. A year
// is required on both sides, and a filename containing "sample" never
// matches.
func IsConfidentMatch(filename, parsedTitle string, parsedYear *int, fileDisplayTitle, candidateTitle string, candidateYear *string) bool {
	if IsSampleName(filename) {
		return false
	}
	if parsedYear == nil || candidateYear == nil {
		return false
	}
	candYear, err := strconv.Atoi(*candidateYear)
	if err != nil {
		return false
	}
	if candidateTitle+" ("+*candidateYear+")" == fileDisplayTitle {
		return true
	}
	if *parsedYear != candYear {
		return false
	}
	return TitleRatio(parsedTitle, candidateTitle) >= FuzzyTitleThreshold
}
