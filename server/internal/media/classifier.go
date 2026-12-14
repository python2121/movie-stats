package media

import "strings"

// Port of MovieClassifier.swift.

type MovieType string

const (
	UHDRemux     MovieType = "4K UHD Remux"
	BluRayRemux  MovieType = "1080p Blu-ray Remux"
	UHDEncode    MovieType = "4K Encode"
	FullHDEncode MovieType = "1080p Encode"
	HDEncode     MovieType = "720p Encode"
	SD           MovieType = "SD"
	Unknown      MovieType = "Unknown"
)

// AllMovieTypes is MovieType.allCases — best quality first.
var AllMovieTypes = []MovieType{UHDRemux, BluRayRemux, UHDEncode, FullHDEncode, HDEncode, SD, Unknown}

type Resolution string

const (
	ResUHD    Resolution = "2160p"
	ResFullHD Resolution = "1080p"
	ResHD     Resolution = "720p"
	ResSD     Resolution = "SD"
)

var remuxCodecs = map[string]bool{"h264": true, "hevc": true, "vc1": true, "mpeg2video": true}

const (
	gib                int64 = 1024 * 1024 * 1024
	BluRayRemuxMinSize       = 15 * gib
	UHDRemuxMinSize          = 30 * gib
)

// ResolutionOf buckets by the long side; nil (ok=false) when unknown.
func ResolutionOf(width, height *int) (Resolution, bool) {
	if width == nil || height == nil || *width <= 0 || *height <= 0 {
		return "", false
	}
	long := max(*width, *height)
	switch {
	case long >= 3000:
		return ResUHD, true
	case long >= 1700:
		return ResFullHD, true
	case long >= 1100:
		return ResHD, true
	}
	return ResSD, true
}

func Classify(width, height *int, codec *string, size int64) MovieType {
	res, ok := ResolutionOf(width, height)
	if !ok {
		return Unknown
	}
	c := ""
	if codec != nil {
		c = strings.ToLower(*codec)
	}
	isRemux := remuxCodecs[c]
	switch res {
	case ResUHD:
		if isRemux && size >= UHDRemuxMinSize {
			return UHDRemux
		}
		return UHDEncode
	case ResFullHD:
		if isRemux && size >= BluRayRemuxMinSize {
			return BluRayRemux
		}
		return FullHDEncode
	case ResHD:
		return HDEncode
	}
	return SD
}
