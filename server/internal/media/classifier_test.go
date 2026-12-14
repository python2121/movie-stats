package media

import "testing"

const testGB int64 = 1024 * 1024 * 1024

func ip(v int) *int                             { return &v }
func sp(v string) *string                       { return &v }
func cls(w, h int, c string, s int64) MovieType { return Classify(ip(w), ip(h), sp(c), s) }

func TestClassifier(t *testing.T) {
	if got := Classify(nil, nil, sp("hevc"), 50*testGB); got != Unknown {
		t.Errorf("nil dims: %v", got)
	}
	cases := []struct {
		w, h int
		c    string
		s    int64
		want MovieType
	}{
		{0, 0, "hevc", 50 * testGB, Unknown},
		{3840, 2160, "hevc", 60 * testGB, UHDRemux},
		{3840, 2160, "hevc", 10 * testGB, UHDEncode},
		{3840, 2160, "av1", 60 * testGB, UHDEncode},
		{1920, 1080, "h264", 20 * testGB, BluRayRemux},
		{1920, 1080, "h264", 5 * testGB, FullHDEncode},
		{1280, 720, "h264", 4 * testGB, HDEncode},
		{640, 480, "h264", 1 * testGB, SD},
		{1920, 800, "av1", 3 * testGB, FullHDEncode},
		{3840, 2160, "HEVC", 60 * testGB, UHDRemux},
	}
	for _, c := range cases {
		if got := cls(c.w, c.h, c.c, c.s); got != c.want {
			t.Errorf("%dx%d %s %d: got %v want %v", c.w, c.h, c.c, c.s, got, c.want)
		}
	}
}
