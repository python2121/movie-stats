// Package media holds pure-logic ports of the Mac app's MovieStatsCore
// parsers and classifiers. No I/O. Each file names the Swift source it ports;
// keep them faithful — the Mac and the server must read the same.
package media

import "strings"

// Port of DirectoryScanner.movieExtensions / extrasFolderNames.

var MovieExtensions = map[string]bool{
	"mp4": true, "mkv": true, "avi": true, "mov": true, "m4v": true, "wmv": true,
	"flv": true, "webm": true, "mpg": true, "mpeg": true, "m2ts": true, "ts": true,
	"vob": true, "ogv": true,
}

var ExtrasFolderNames = map[string]bool{
	"behind the scenes": true,
	"deleted scenes":    true,
	"extras":            true,
	"featurettes":       true,
	"interviews":        true,
	"scenes":            true,
	"shorts":            true,
	"trailers":          true,
	"other":             true,
	"sample":            true,
	"samples":           true,
}

// Ext returns the lowercased extension without the dot, NSString-style: a
// leading dot (hidden file) is not an extension.
func Ext(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i <= 0 || i == len(name)-1 || strings.ContainsRune(name[i:], '/') {
		return ""
	}
	return strings.ToLower(name[i+1:])
}

// TrimExt is NSString.deletingPathExtension for a bare filename.
func TrimExt(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i <= 0 || i == len(name)-1 {
		return name
	}
	return name[:i]
}

func IsMovieExtension(name string) bool { return MovieExtensions[Ext(name)] }

// IsUnderExtrasFolder reports whether any folder component of a
// root-relative path (the filename itself excluded) is an extras folder.
func IsUnderExtrasFolder(relPath string) bool {
	parts := strings.Split(relPath, "/")
	for _, p := range parts[:len(parts)-1] {
		if ExtrasFolderNames[strings.ToLower(p)] {
			return true
		}
	}
	return false
}

// IsSampleName mirrors the isConfidentMatch sample guard: any filename
// containing "sample" is a scene-release sample, never a main movie.
func IsSampleName(filename string) bool {
	return strings.Contains(strings.ToLower(filename), "sample")
}

// ExtrasCategory is ExtrasScanner.category(forPath:): the extras-folder
// component nearest the file, display-cased; "Other" when none.
func ExtrasCategory(path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	for i := len(parts) - 2; i >= 0; i-- {
		if ExtrasFolderNames[strings.ToLower(parts[i])] {
			return Capitalized(parts[i])
		}
	}
	return "Other"
}

// Capitalized approximates Foundation's String.capitalized: first letter of
// each whitespace-separated word upper-cased, the rest lower-cased.
func Capitalized(s string) string {
	var b strings.Builder
	start := true
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			start = true
			b.WriteRune(r)
			continue
		}
		if start {
			b.WriteString(strings.ToUpper(string(r)))
			start = false
		} else {
			b.WriteString(strings.ToLower(string(r)))
		}
	}
	return b.String()
}
