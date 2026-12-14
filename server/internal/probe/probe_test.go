package probe

import "testing"

const sample = `{
 "streams": [
  {"codec_type":"video","codec_name":"hevc","width":3840,"height":1600,"pix_fmt":"yuv420p10le",
   "color_transfer":"smpte2084","side_data_list":[{"side_data_type":"DOVI configuration record"}]},
  {"codec_type":"video","codec_name":"mjpeg","width":320,"height":240},
  {"codec_type":"audio","codec_name":"truehd","channels":8,"tags":{"language":"eng"}},
  {"codec_type":"audio","codec_name":"ac3","channels":6},
  {"codec_type":"subtitle","codec_name":"hdmv_pgs_subtitle","tags":{"language":"fre"}}
 ],
 "format": {"format_name":"matroska,webm","bit_rate":"58123456","duration":"7384.512000"}
}`

func TestParse(t *testing.T) {
	i, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if *i.Width != 3840 || *i.Height != 1600 || *i.VideoCodec != "hevc" || !i.Is10Bit || *i.HDRFormat != "HDR10" || !i.DolbyVision {
		t.Errorf("video: %+v", i)
	}
	if i.VideoTracks != 2 || i.AudioTracks != 2 || i.SubtitleTracks != 1 {
		t.Errorf("counts: %+v", i)
	}
	if *i.Bitrate != 58123456 || *i.Duration != 7384.512 || *i.Container != "matroska,webm" {
		t.Errorf("format: %+v", i)
	}
	if i.AudioLanguages[1] != "und" || i.AudioChannels[0] != 8 || i.SubtitleLanguages[0] != "fre" {
		t.Errorf("tracks: %+v", i)
	}
}

func TestParseHLGAnd8Bit(t *testing.T) {
	i, err := Parse([]byte(`{"streams":[{"codec_type":"video","codec_name":"h264","pix_fmt":"yuv420p","color_transfer":"arib-std-b67"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if i.Is10Bit || *i.HDRFormat != "HLG" || i.DolbyVision || i.Bitrate != nil || i.Duration != nil {
		t.Errorf("%+v", i)
	}
}

func TestParseGarbage(t *testing.T) {
	if _, err := Parse([]byte("not json")); err == nil {
		t.Error("expected error")
	}
}
