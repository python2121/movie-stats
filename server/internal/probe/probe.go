// Package probe runs ffprobe and interprets its JSON — a port of
// Sources/MovieStats/Services/MediaProbe.swift.
package probe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type Info struct {
	Width, Height     *int
	Duration          *float64
	Bitrate           *int64
	VideoCodec        *string
	Container         *string
	PixFmt            *string
	Is10Bit           bool
	HDRFormat         *string
	DolbyVision       bool
	VideoTracks       int
	AudioTracks       int
	SubtitleTracks    int
	AudioCodecs       []string
	AudioChannels     []int
	AudioLanguages    []string
	SubtitleCodecs    []string
	SubtitleLanguages []string
}

// ErrUnavailable means ffprobe itself couldn't be run; no file is at fault.
var ErrUnavailable = errors.New("ffprobe not available")

type FFprobe struct {
	Path    string
	Timeout time.Duration
}

func (f FFprobe) Probe(ctx context.Context, path string) (*Info, error) {
	timeout := f.Timeout
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	if _, err := exec.LookPath(f.Path); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.Path, "-v", "quiet", "-print_format", "json", "-show_streams", "-show_format", path)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("ffprobe timed out after %s", timeout)
		}
		return nil, fmt.Errorf("ffprobe: %w", err)
	}
	return Parse(out.Bytes())
}

type result struct {
	Streams []stream `json:"streams"`
	Format  *struct {
		FormatName *string `json:"format_name"`
		BitRate    *string `json:"bit_rate"`
		Duration   *string `json:"duration"`
	} `json:"format"`
}

type stream struct {
	CodecType     *string `json:"codec_type"`
	CodecName     *string `json:"codec_name"`
	Width         *int    `json:"width"`
	Height        *int    `json:"height"`
	PixFmt        *string `json:"pix_fmt"`
	ColorTransfer *string `json:"color_transfer"`
	Channels      *int    `json:"channels"`
	SideDataList  []struct {
		SideDataType *string `json:"side_data_type"`
	} `json:"side_data_list"`
	Tags *struct {
		Language *string `json:"language"`
	} `json:"tags"`
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (s stream) language() string {
	if s.Tags == nil || s.Tags.Language == nil {
		return "und"
	}
	return *s.Tags.Language
}

func Parse(data []byte) (*Info, error) {
	var r result
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("ffprobe output: %w", err)
	}
	var video, audio, subs []stream
	for _, s := range r.Streams {
		switch deref(s.CodecType) {
		case "video":
			video = append(video, s)
		case "audio":
			audio = append(audio, s)
		case "subtitle":
			subs = append(subs, s)
		}
	}
	info := &Info{VideoTracks: len(video), AudioTracks: len(audio), SubtitleTracks: len(subs)}
	// The first video stream is the primary — resolution/codec/HDR refer to it.
	if len(video) > 0 {
		p := video[0]
		info.Width, info.Height, info.VideoCodec, info.PixFmt = p.Width, p.Height, p.CodecName, p.PixFmt
		if p.PixFmt != nil {
			info.Is10Bit = strings.Contains(*p.PixFmt, "10le") || strings.Contains(*p.PixFmt, "10be")
		}
		switch deref(p.ColorTransfer) {
		case "smpte2084":
			v := "HDR10"
			info.HDRFormat = &v
		case "arib-std-b67":
			v := "HLG"
			info.HDRFormat = &v
		}
		for _, sd := range p.SideDataList {
			if strings.Contains(strings.ToLower(deref(sd.SideDataType)), "dovi") {
				info.DolbyVision = true
			}
		}
	}
	if f := r.Format; f != nil {
		if f.Duration != nil {
			if d, err := strconv.ParseFloat(*f.Duration, 64); err == nil {
				info.Duration = &d
			}
		}
		if f.BitRate != nil {
			if b, err := strconv.ParseInt(*f.BitRate, 10, 64); err == nil {
				info.Bitrate = &b
			}
		}
		info.Container = f.FormatName
	}
	info.AudioCodecs, info.AudioChannels, info.AudioLanguages = []string{}, []int{}, []string{}
	for _, s := range audio {
		info.AudioCodecs = append(info.AudioCodecs, deref(s.CodecName))
		ch := 0
		if s.Channels != nil {
			ch = *s.Channels
		}
		info.AudioChannels = append(info.AudioChannels, ch)
		info.AudioLanguages = append(info.AudioLanguages, s.language())
	}
	info.SubtitleCodecs, info.SubtitleLanguages = []string{}, []string{}
	for _, s := range subs {
		info.SubtitleCodecs = append(info.SubtitleCodecs, deref(s.CodecName))
		info.SubtitleLanguages = append(info.SubtitleLanguages, s.language())
	}
	return info, nil
}
