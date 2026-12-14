package media

import "testing"

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func rep(s string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = s
	}
	return out
}

func TestItemizedAudio(t *testing.T) {
	tr := Tracks{AudioTracks: 2, AudioCodecs: []string{"truehd", "ac3"}, AudioChannels: []int{8, 6}, AudioLanguages: []string{"eng", "und"}}
	eq(t, AudioTracksSummary(tr), "2 — English TrueHD 7.1, AC-3 5.1")
}

func TestGroupedByLanguage(t *testing.T) {
	tr := Tracks{SubtitleTracks: 7, SubtitleCodecs: rep("subrip", 7), SubtitleLanguages: []string{"eng", "eng", "fre", "eng", "und", "fre", "eng"}}
	eq(t, SubtitleTracksSummary(tr), "7 — English ×4, French ×2, Unknown ×1")
}

func TestGroupedByCodec(t *testing.T) {
	tr := Tracks{SubtitleTracks: 6, SubtitleCodecs: []string{"subrip", "subrip", "hdmv_pgs_subtitle", "subrip", "hdmv_pgs_subtitle", "dvd_subtitle"}, SubtitleLanguages: rep("und", 6)}
	eq(t, SubtitleTracksSummary(tr), "6 — SRT ×3, PGS ×2, VobSub ×1")
}

func TestCountOnly(t *testing.T) {
	eq(t, AudioTracksSummary(Tracks{AudioTracks: 3}), "3")
	eq(t, AudioTracksSummary(Tracks{}), "0")
}

func resLabel(w, h *int) string {
	s, ok := ResolutionLabel(w, h)
	if !ok {
		return "<nil>"
	}
	return s
}

func TestResolutionLabel(t *testing.T) {
	eq(t, resLabel(ip(3840), ip(2160)), "2160p")
	eq(t, resLabel(ip(1920), ip(800)), "1080p")
	eq(t, resLabel(ip(1440), ip(1080)), "720p")
	eq(t, resLabel(ip(720), ip(576)), "720×576")
	eq(t, resLabel(nil, ip(1080)), "<nil>")
	eq(t, cls(1440, 1080, "h264", 1), HDEncode)
}

func TestNumericLabels(t *testing.T) {
	lbl := func(s string, ok bool) string {
		if !ok {
			return "<nil>"
		}
		return s
	}
	i := func(v int) *int { return &v }
	f := func(v float64) *float64 { return &v }
	b := func(v int64) *int64 { return &v }
	eq(t, lbl(RuntimeLabel(i(134))), "2h 14m")
	eq(t, lbl(RuntimeLabel(i(120))), "2h")
	eq(t, lbl(RuntimeLabel(i(45))), "45m")
	eq(t, lbl(RuntimeLabel(i(0))), "<nil>")
	eq(t, lbl(DurationLabel(f(3723))), "1h 2m 3s")
	eq(t, lbl(DurationLabel(f(59.4))), "59s")
	eq(t, lbl(BitrateLabel(b(24_500_000))), "24.5 Mbps")
	eq(t, lbl(BitrateLabel(b(0))), "<nil>")
}

func TestCodecLabels(t *testing.T) {
	eq(t, VideoCodecLabel("hevc"), "HEVC")
	eq(t, VideoCodecLabel("h264"), "H.264")
	eq(t, VideoCodecLabel("weird"), "WEIRD")
	eq(t, AudioCodecLabel("pcm_s24le"), "PCM")
	eq(t, LocalizedLanguage("jpn"), "Japanese")
	eq(t, LocalizedLanguage("und"), "Unknown")
	eq(t, ChannelLabel(6), "5.1")
	eq(t, ChannelLabel(3), "3ch")
}
