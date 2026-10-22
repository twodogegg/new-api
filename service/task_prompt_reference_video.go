package service

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
)

// Reference video handling mirrors the H3-Context-IR contract: a reference
// video is never forwarded as a URL. It is downloaded, probed, and sampled into
// frames so the rewriting model can read the actual visible content. The frames
// join the request as images next to a per-frame timestamp, which is what the
// model needs to describe motion, cuts, and continuity.
const (
	maxReferenceVideoBytes   = 50 << 20
	maxReferenceVideoSeconds = 15
	minReferenceVideoSeconds = 2
	// maxReferenceVideoFrames bounds both the request body and the time spent
	// sampling; four frames cover first, last, and the interior beats.
	maxReferenceVideoFrames = 4
	frameProbeTimeout       = 35 * time.Second
)

var sceneTimePattern = regexp.MustCompile(`pts_time:([\d.]+)`)

// ReferenceVideo describes one downloaded reference video after sampling.
type ReferenceVideo struct {
	Label    string
	Duration float64
	Cuts     []float64
	HasAudio bool
	Frames   []VideoFrame
}

type VideoFrame struct {
	Seconds float64
	DataURL string
}

// ReferenceVideoFrames downloads and samples one reference video. The
// temporary file is removed before returning.
func ReferenceVideoFrames(ctx context.Context, client *http.Client, url string, label int) (ReferenceVideo, error) {
	body, contentType, err := downloadReferenceVideo(ctx, client, url, label)
	if err != nil {
		return ReferenceVideo{}, err
	}
	suffix := videoSuffix(contentType, url)
	temporary, err := os.CreateTemp("", "new-api-refvideo-*"+suffix)
	if err != nil {
		return ReferenceVideo{}, fmt.Errorf("reference video #%d: cannot stage the download", label)
	}
	defer os.Remove(temporary.Name())
	if _, err = temporary.Write(body); err != nil {
		temporary.Close()
		return ReferenceVideo{}, fmt.Errorf("reference video #%d: cannot stage the download", label)
	}
	if err = temporary.Close(); err != nil {
		return ReferenceVideo{}, fmt.Errorf("reference video #%d: cannot stage the download", label)
	}
	return sampleReferenceVideo(ctx, temporary.Name(), label)
}

func downloadReferenceVideo(ctx context.Context, client *http.Client, url string, label int) ([]byte, string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, "", fmt.Errorf("reference video #%d URL is invalid", label)
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, "", fmt.Errorf("reference video cannot be downloaded")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("reference video download failed with HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxReferenceVideoBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("reference video cannot be downloaded")
	}
	if len(body) > maxReferenceVideoBytes {
		return nil, "", fmt.Errorf("reference video exceeds %d MB", maxReferenceVideoBytes>>20)
	}
	return body, response.Header.Get("Content-Type"), nil
}

func videoSuffix(contentType, url string) string {
	if strings.Contains(contentType, "quicktime") {
		return ".mov"
	}
	if strings.Contains(contentType, "mp4") {
		return ".mp4"
	}
	switch strings.ToLower(filepath.Ext(strings.SplitN(url, "?", 2)[0])) {
	case ".mov":
		return ".mov"
	case ".mp4":
		return ".mp4"
	default:
		return ".mp4"
	}
}

type probeStream struct {
	CodecType string `json:"codec_type"`
	CodecName string `json:"codec_name"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
}

type probeResult struct {
	Streams []probeStream `json:"streams"`
	Format  struct {
		Duration   string `json:"duration"`
		FormatName string `json:"format_name"`
	} `json:"format"`
}

// sampleReferenceVideo validates the staged file and samples frames from it.
// Errors name the reference only; they never carry the URL, which may hold a
// credential in its query.
func sampleReferenceVideo(ctx context.Context, path string, label int) (ReferenceVideo, error) {
	probeContext, cancel := context.WithTimeout(ctx, frameProbeTimeout)
	defer cancel()
	probeOut, err := exec.CommandContext(probeContext, "ffprobe",
		"-v", "error",
		"-show_entries", "format=duration,format_name:stream=codec_type,codec_name,width,height",
		"-of", "json", path,
	).Output()
	if err != nil {
		return ReferenceVideo{}, fmt.Errorf("reference video #%d cannot be analyzed; the gateway needs ffmpeg installed", label)
	}
	var probe probeResult
	if err = common.Unmarshal(probeOut, &probe); err != nil {
		return ReferenceVideo{}, fmt.Errorf("reference video #%d has unreadable metadata", label)
	}
	if !strings.Contains(probe.Format.FormatName, "mp4") && !strings.Contains(probe.Format.FormatName, "mov") {
		return ReferenceVideo{}, fmt.Errorf("reference video #%d must be MP4 or MOV", label)
	}
	duration, parseErr := strconv.ParseFloat(probe.Format.Duration, 64)
	if parseErr != nil || duration < minReferenceVideoSeconds || duration > maxReferenceVideoSeconds {
		return ReferenceVideo{}, fmt.Errorf("reference video #%d must be between %d and %d seconds", label, minReferenceVideoSeconds, maxReferenceVideoSeconds)
	}
	video := ReferenceVideo{Label: fmt.Sprintf("<Video %d>", label), Duration: duration}
	for _, stream := range probe.Streams {
		if stream.CodecType == "audio" {
			video.HasAudio = true
			continue
		}
		if stream.CodecType != "video" {
			continue
		}
		if stream.CodecName != "h264" && stream.CodecName != "hevc" {
			return ReferenceVideo{}, fmt.Errorf("reference video #%d must use H.264 or H.265", label)
		}
		if stream.Width < 256 || stream.Width > 5760 || stream.Height < 256 || stream.Height > 5760 {
			return ReferenceVideo{}, fmt.Errorf("reference video #%d has unsupported dimensions", label)
		}
	}

	cuts, _ := detectSceneCuts(ctx, path, duration)
	video.Cuts = cuts
	for index, seconds := range frameTimes(duration, cuts) {
		framePath := path + fmt.Sprintf(".frame-%d.jpg", index)
		frameOut, frameErr := exec.CommandContext(probeContext, "ffmpeg",
			"-hide_banner", "-loglevel", "error",
			"-ss", strconv.FormatFloat(seconds, 'f', 3, 64),
			"-i", path, "-frames:v", "1",
			"-vf", "scale='min(1280,iw)':-2", "-q:v", "3", "-y", framePath,
		).Output()
		_ = frameOut
		if frameErr != nil {
			os.Remove(framePath)
			continue
		}
		encoded, readErr := os.ReadFile(framePath)
		os.Remove(framePath)
		if readErr != nil || len(encoded) == 0 {
			continue
		}
		video.Frames = append(video.Frames, VideoFrame{
			Seconds: seconds,
			DataURL: "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(encoded),
		})
	}
	if len(video.Frames) == 0 {
		return ReferenceVideo{}, fmt.Errorf("reference video #%d produced no readable frame", label)
	}
	return video, nil
}

// detectSceneCuts reports the interior scene changes. A build without the
// scene filter still samples regular frames, so this stays best effort.
func detectSceneCuts(ctx context.Context, path string, duration float64) ([]float64, error) {
	cutContext, cancel := context.WithTimeout(ctx, frameProbeTimeout)
	defer cancel()
	command := exec.CommandContext(cutContext, "ffmpeg",
		"-hide_banner", "-i", path,
		"-vf", `select=gt(scene\,0.2),showinfo`,
		"-an", "-f", "null", "-",
	)
	output, err := command.CombinedOutput()
	if err != nil && len(output) == 0 {
		return nil, err
	}
	var cuts []float64
	for _, match := range sceneTimePattern.FindAllSubmatch(output, -1) {
		value, parseErr := strconv.ParseFloat(string(match[1]), 64)
		if parseErr != nil || value <= 0.2 || value >= duration-0.2 {
			continue
		}
		cuts = append(cuts, value)
	}
	return cuts, nil
}

// frameTimes picks the frames to sample: the first and last frame, then the
// detected cuts, then evenly spaced interior samples. Temporal anchors beat
// uniform sampling because they land on the action the model must describe.
func frameTimes(duration float64, cuts []float64) []float64 {
	anchors := []float64{0}
	last := duration - 0.25
	if last > 0 {
		anchors = append(anchors, last)
	}
	for _, cut := range cuts {
		if len(anchors) >= maxReferenceVideoFrames {
			break
		}
		anchors = append(anchors, cut)
	}
	for step := 1; len(anchors) < maxReferenceVideoFrames; step++ {
		value := 2.5 * float64(step)
		if value >= duration {
			break
		}
		duplicate := false
		for _, existing := range anchors {
			if value < existing+0.35 && value > existing-0.35 {
				duplicate = true
				break
			}
		}
		if !duplicate {
			anchors = append(anchors, value)
		}
	}
	if len(anchors) > maxReferenceVideoFrames {
		anchors = anchors[:maxReferenceVideoFrames]
	}
	// Report frames in playback order.
	slices.Sort(anchors)
	return anchors
}
