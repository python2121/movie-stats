package media

import (
	"strconv"
	"strings"
	"unicode"
)

// Port of SubtitleClassifier.swift (parse / compose / folder aliases).

var SubtitleExtensions = map[string]bool{
	"srt": true, "ass": true, "ssa": true, "sub": true, "idx": true, "vtt": true, "sup": true, "smi": true,
}

var subtitleFolderAliases = map[string]bool{
	"subs": true, "subtitles": true, "subtitle": true, "sub": true, "subz": true, "s": true,
}

const CanonicalSubtitleFolder = "Subs"

func IsSubtitleExtension(ext string) bool { return SubtitleExtensions[strings.ToLower(ext)] }

func IsSubtitleFolderAlias(folder string) bool {
	lower := strings.ToLower(folder)
	if subtitleFolderAliases[lower] {
		return true
	}
	for _, alias := range []string{"subtitles", "subtitle", "subs"} {
		if !strings.HasPrefix(lower, alias) {
			continue
		}
		rest := []rune(lower[len(alias):])
		if len(rest) == 0 {
			return true
		}
		if !unicode.IsLetter(rest[0]) && !unicode.IsNumber(rest[0]) {
			return true
		}
	}
	return false
}

type SubtitleInfo struct {
	Lang       string // "" when none detected
	Forced     bool
	SDH        bool
	Descriptor string // "" when none
}

func ParseSubtitle(filename string) SubtitleInfo {
	stem := TrimExt(filename)
	raw := strings.FieldsFunc(stem, func(r rune) bool { return strings.ContainsRune(".-_ ()[]", r) })
	tokens := make([]string, len(raw))
	for i, t := range raw {
		tokens[i] = strings.ToLower(t)
	}
	var out SubtitleInfo
	for i := 0; i+1 < len(tokens); i++ {
		if tokens[i] == "hearing" && tokens[i+1] == "impaired" {
			out.SDH = true
			break
		}
	}
	for _, tok := range tokens {
		if forcedTags[tok] {
			out.Forced = true
			continue
		}
		if sdhTags[tok] {
			out.SDH = true
			continue
		}
		if out.Descriptor == "" {
			if d, ok := descriptorMap[tok]; ok {
				out.Descriptor = d
				continue
			}
		}
		if out.Lang == "" {
			if l, ok := subtitleLanguageMap[tok]; ok {
				out.Lang = l
			}
		}
	}
	return out
}

func ComposeSubtitle(base, lang string, forced, sdh bool, descriptor string, numericSuffix *int, ext string) string {
	name := base
	if lang != "" {
		name += "." + lang
	}
	if descriptor != "" {
		name += "." + descriptor
	}
	if sdh {
		name += ".sdh"
	}
	if forced {
		name += ".forced"
	}
	if numericSuffix != nil {
		name += "." + strconv.Itoa(*numericSuffix)
	}
	if ext == "" {
		return name
	}
	return name + "." + ext
}

func ExtractNumericSuffix(filename string) *int {
	stem := TrimExt(filename)
	i := strings.LastIndexByte(stem, '.')
	if i < 0 {
		return nil
	}
	tail := stem[i+1:]
	if tail == "" {
		return nil
	}
	for _, r := range tail {
		if r < '0' || r > '9' {
			return nil
		}
	}
	n, err := strconv.Atoi(tail)
	if err != nil || n < 2 {
		return nil
	}
	return &n
}

var forcedTags = map[string]bool{"forced": true, "force": true}

// "hi" is deliberately absent: it's also ISO 639-1 Hindi.
var sdhTags = map[string]bool{"sdh": true, "cc": true, "hearingimpaired": true}

func aliasTable(entries [][]string) map[string]string {
	m := map[string]string{}
	for _, e := range entries {
		for _, a := range e[1:] {
			m[a] = e[0]
		}
	}
	return m
}

var descriptorMap = aliasTable([][]string{
	{"commentary", "commentary", "comm", "comment", "commentaries"},
	{"director", "director", "directors"},
	{"cast", "cast"},
	{"crew", "crew"},
	{"behindthescenes", "bts", "behindthescenes"},
	{"simplified", "simplified", "simp"},
	{"traditional", "traditional", "trad"},
	{"brazilian", "brazilian"},
	{"latin", "latin", "latinamerican"},
	{"european", "european"},
	{"canadian", "canadian"},
	{"british", "british"},
})

var subtitleLanguageMap = aliasTable([][]string{
	{"en", "en", "eng", "english"},
	{"fr", "fr", "fre", "fra", "french"},
	{"es", "es", "spa", "esp", "spanish", "esmx", "es419", "eses"},
	{"de", "de", "deu", "ger", "german"},
	{"it", "it", "ita", "italian"},
	{"pt", "pt", "por", "portuguese", "ptbr", "ptpt"},
	{"ru", "ru", "rus", "russian"},
	{"ja", "ja", "jpn", "japanese"},
	{"ko", "ko", "kor", "korean"},
	{"zh", "zh", "chi", "zho", "cmn", "chinese", "mandarin", "cantonese"},
	{"nl", "nl", "nld", "dut", "dutch"},
	{"pl", "pl", "pol", "polish"},
	{"sv", "sv", "swe", "swedish"},
	{"no", "no", "nor", "nob", "nno", "norwegian"},
	{"da", "da", "dan", "danish"},
	{"fi", "fi", "fin", "finnish"},
	{"tr", "tr", "tur", "turkish"},
	{"ar", "ar", "ara", "arabic"},
	{"he", "he", "heb", "hebrew"},
	{"cs", "cs", "cze", "ces", "czech"},
	{"hu", "hu", "hun", "hungarian"},
	{"ro", "ro", "rum", "ron", "romanian"},
	{"bg", "bg", "bul", "bulgarian"},
	{"uk", "uk", "ukr", "ukrainian"},
	{"el", "el", "ell", "gre", "greek"},
	{"th", "th", "tha", "thai"},
	{"vi", "vi", "vie", "vietnamese"},
	{"hi", "hin", "hindi"},
	{"id", "id", "ind", "indonesian"},
	{"ms", "ms", "msa", "may", "malay"},
	{"fa", "fa", "per", "fas", "persian", "farsi"},
	{"lv", "lv", "lav", "latvian"},
	{"lt", "lt", "lit", "lithuanian"},
	{"sk", "sk", "slo", "slk", "slovak"},
	{"sl", "sl", "slv", "slovene", "slovenian"},
	{"et", "et", "est", "estonian"},
	{"hr", "hr", "hrv", "croatian"},
	{"ca", "ca", "cat", "catalan"},
	{"gl", "gl", "glg", "galician"},
	{"eu", "eu", "eus", "baq", "basque"},
	{"cy", "cy", "wel", "cym", "welsh"},
	{"ga", "ga", "gle", "irish"},
	{"is", "is", "ice", "isl", "icelandic"},
	{"af", "af", "afr", "afrikaans"},
	{"sw", "sw", "swa", "swahili"},
	{"sq", "sq", "alb", "sqi", "albanian"},
	{"sr", "sr", "srp", "scc", "serbian"},
	{"bs", "bs", "bos", "bosnian"},
	{"mk", "mk", "mac", "mkd", "macedonian"},
	{"tl", "tl", "tgl", "fil", "tagalog", "filipino"},
	{"bn", "bn", "ben", "bengali"},
	{"ta", "ta", "tam", "tamil"},
	{"te", "te", "tel", "telugu"},
	{"mr", "mr", "mar", "marathi"},
	{"pa", "pa", "pan", "punjabi"},
	{"ur", "ur", "urd", "urdu"},
})
