package media

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// MediaInfo is the subset of ffprobe output that decides whether a remux can
// work.
type MediaInfo struct {
	VideoCodec string        `json:"videoCodec"`
	AudioCodec string        `json:"audioCodec"`
	Duration   time.Duration `json:"duration"`
}

type probeOutput struct {
	Streams []struct {
		CodecName string `json:"codec_name"`
		CodecType string `json:"codec_type"`
	} `json:"streams"`
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

// Probe runs ffprobe on an indexed local file.
func Probe(ctx context.Context, ffprobePath, input, tmpDir string) (*MediaInfo, error) {
	if ffprobePath == "" {
		return nil, fmt.Errorf("ffprobe is unavailable")
	}
	if strings.HasPrefix(input, "-") {
		return nil, fmt.Errorf("invalid input path")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffprobePath,
		"-v", "error",
		"-hide_banner",
		"-show_entries", "stream=codec_type,codec_name",
		"-show_entries", "format=duration",
		"-of", "json",
		input,
	)
	hideWindow(cmd)
	cmd.Env = childEnv(tmpDir)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("ffprobe: %w", err)
	}
	var parsed probeOutput
	if err := json.Unmarshal(out, &parsed); err != nil {
		return nil, fmt.Errorf("parse ffprobe output: %w", err)
	}
	info := &MediaInfo{}
	for _, s := range parsed.Streams {
		switch s.CodecType {
		case "video":
			if info.VideoCodec == "" {
				info.VideoCodec = strings.ToLower(s.CodecName)
			}
		case "audio":
			if info.AudioCodec == "" {
				info.AudioCodec = strings.ToLower(s.CodecName)
			}
		}
	}
	if d, err := strconv.ParseFloat(parsed.Format.Duration, 64); err == nil && d > 0 {
		info.Duration = time.Duration(d * float64(time.Second))
	}
	if info.VideoCodec == "" {
		return info, fmt.Errorf("no video stream")
	}
	return info, nil
}

// RemuxCompatible reports whether codecs can be copied into MP4 and played by
// a browser. Empty audio means a silent video.
func RemuxCompatible(info *MediaInfo) (bool, string) {
	if info == nil {
		return false, "probe_failed"
	}
	if info.VideoCodec != "h264" {
		return false, "codec_unsupported"
	}
	switch info.AudioCodec {
	case "", "aac", "mp3":
		return true, ""
	default:
		return false, "codec_unsupported"
	}
}
