package media

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Port of MediaLabels.swift. Strings must match the Mac chip for chip.

const detailedListThreshold = 5

// Tracks is the per-file probe data the summaries read.
type Tracks struct {
	AudioTracks       int
	AudioCodecs       []string
	AudioChannels     []int
	AudioLanguages    []string
	SubtitleTracks    int
	SubtitleCodecs    []string
	SubtitleLanguages []string
}

func AudioTracksSummary(t Tracks) string {
	return tracksDetail(t.AudioTracks, t.AudioCodecs, t.AudioLanguages, AudioCodecLabel, func(i int) string {
		ch := 0
		if i < len(t.AudioChannels) {
			ch = t.AudioChannels[i]
		}
		return ChannelLabel(ch)
	})
}

func SubtitleTracksSummary(t Tracks) string {
	return tracksDetail(t.SubtitleTracks, t.SubtitleCodecs, t.SubtitleLanguages, SubtitleCodecLabel, func(int) string { return "" })
}

func tracksDetail(total int, codecs, languages []string, labeler func(string) string, suffix func(int) string) string {
	if total <= 0 {
		return "0"
	}
	if len(codecs) == 0 {
		return strconv.Itoa(total)
	}
	if len(codecs) <= detailedListThreshold {
		parts := make([]string, len(codecs))
		for i, codec := range codecs {
			var bits []string
			if lang := LocalizedLanguageAt(i, languages); lang != "Unknown" {
				bits = append(bits, lang)
			}
			bits = append(bits, labeler(codec))
			if s := suffix(i); s != "" {
				bits = append(bits, s)
			}
			parts[i] = strings.Join(bits, " ")
		}
		return fmt.Sprintf("%d — %s", total, strings.Join(parts, ", "))
	}
	known := false
	for _, code := range languages {
		l := strings.ToLower(code)
		if l != "" && l != "und" && l != "unknown" {
			known = true
			break
		}
	}
	var grouped string
	if known {
		grouped = groupedByLanguage(languages, len(codecs))
	} else {
		grouped = groupedByCodec(codecs, labeler)
	}
	return fmt.Sprintf("%d — %s", total, grouped)
}

func groupedByLanguage(languages []string, totalTracks int) string {
	counts := map[string]int{}
	for i := 0; i < totalTracks; i++ {
		code := "und"
		if i < len(languages) {
			code = languages[i]
		}
		counts[LocalizedLanguage(code)]++
	}
	return joinCounts(counts)
}

func groupedByCodec(codecs []string, labeler func(string) string) string {
	counts := map[string]int{}
	for _, c := range codecs {
		counts[labeler(c)]++
	}
	return joinCounts(counts)
}

// joinCounts sorts by (count, label) descending — the Swift tuple compare.
func joinCounts(counts map[string]int) string {
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if counts[a] != counts[b] {
			return counts[a] > counts[b]
		}
		return a > b
	})
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s ×%d", k, counts[k])
	}
	return strings.Join(parts, ", ")
}

func SubtitleCodecLabel(codec string) string {
	switch strings.ToLower(codec) {
	case "subrip":
		return "SRT"
	case "hdmv_pgs_subtitle":
		return "PGS"
	case "dvd_subtitle":
		return "VobSub"
	case "ass":
		return "ASS"
	case "ssa":
		return "SSA"
	case "mov_text":
		return "MOV Text"
	case "webvtt":
		return "WebVTT"
	case "":
		return "?"
	}
	return codec
}

func AudioCodecLabel(codec string) string {
	switch strings.ToLower(codec) {
	case "truehd":
		return "TrueHD"
	case "dts":
		return "DTS"
	case "eac3":
		return "E-AC-3"
	case "ac3":
		return "AC-3"
	case "aac":
		return "AAC"
	case "flac":
		return "FLAC"
	case "mp3":
		return "MP3"
	case "opus":
		return "Opus"
	case "vorbis":
		return "Vorbis"
	case "pcm_s16le", "pcm_s24le", "pcm_s32le", "pcm_f32le":
		return "PCM"
	case "":
		return "?"
	}
	return strings.ToUpper(codec)
}

func VideoCodecLabel(codec string) string {
	switch strings.ToLower(codec) {
	case "hevc":
		return "HEVC"
	case "h264":
		return "H.264"
	case "av1":
		return "AV1"
	case "vc1":
		return "VC-1"
	case "mpeg2video":
		return "MPEG-2"
	case "mpeg4":
		return "MPEG-4"
	case "vp9":
		return "VP9"
	case "":
		return "?"
	}
	return strings.ToUpper(codec)
}

func LocalizedLanguageAt(i int, languages []string) string {
	code := "und"
	if i < len(languages) {
		code = languages[i]
	}
	return LocalizedLanguage(code)
}

func LocalizedLanguage(code string) string {
	n := strings.ToLower(code)
	if n == "" || n == "und" {
		return "Unknown"
	}
	if name, ok := languageNames[n]; ok {
		return Capitalized(name)
	}
	return strings.ToUpper(n)
}

func ChannelLabel(count int) string {
	switch count {
	case 0:
		return ""
	case 1:
		return "1.0"
	case 2:
		return "2.0"
	case 6:
		return "5.1"
	case 7:
		return "6.1"
	case 8:
		return "7.1"
	}
	return fmt.Sprintf("%dch", count)
}

// ResolutionLabel: "2160p"/"1080p"/"720p", or "W×H" below 720p.
func ResolutionLabel(width, height *int) (string, bool) {
	r, ok := ResolutionOf(width, height)
	if !ok {
		return "", false
	}
	if r == ResSD {
		return fmt.Sprintf("%d×%d", *width, *height), true
	}
	return string(r), true
}

func BitrateLabel(bitrate *int64) (string, bool) {
	if bitrate == nil || *bitrate <= 0 {
		return "", false
	}
	return fmt.Sprintf("%.1f Mbps", float64(*bitrate)/1_000_000), true
}

func RuntimeLabel(minutes *int) (string, bool) {
	if minutes == nil || *minutes <= 0 {
		return "", false
	}
	h, m := *minutes/60, *minutes%60
	if h > 0 {
		if m > 0 {
			return fmt.Sprintf("%dh %dm", h, m), true
		}
		return fmt.Sprintf("%dh", h), true
	}
	return fmt.Sprintf("%dm", m), true
}

func DurationLabel(seconds *float64) (string, bool) {
	if seconds == nil || *seconds <= 0 {
		return "", false
	}
	total := int(math.Round(*seconds))
	h, m, s := total/3600, (total%3600)/60, total%60
	if h > 0 {
		return fmt.Sprintf("%dh %dm %ds", h, m, s), true
	}
	if m > 0 {
		return fmt.Sprintf("%dm %ds", m, s), true
	}
	return fmt.Sprintf("%ds", s), true
}
