package service

import (
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFrameTimesPicksTemporalAnchors(t *testing.T) {
	for _, tc := range []struct {
		name     string
		duration float64
		cuts     []float64
		want     []float64
	}{
		{
			name:     "cuts beat uniform sampling and stay in playback order",
			duration: 10,
			cuts:     []float64{3.2, 6.8},
			want:     []float64{0, 3.2, 6.8, 9.75},
		},
		{
			name:     "a short clip keeps the last frame and fills the interior",
			duration: 4,
			want:     []float64{0, 2.5, 3.75},
		},
		{
			// The first and last frame are always kept, so only the first
			// two cuts fit before the cap.
			name:     "extra cuts are capped at the frame limit",
			duration: 15,
			cuts:     []float64{2, 4, 6, 8, 10, 12},
			want:     []float64{0, 2, 4, 14.75},
		},
		{
			name:     "a two second clip anchors both ends",
			duration: 2,
			want:     []float64{0, 1.75},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := frameTimes(tc.duration, tc.cuts)
			assert.LessOrEqual(t, len(got), maxReferenceVideoFrames)
			for i := 1; i < len(got); i++ {
				assert.Less(t, got[i-1], got[i], "frames must be in playback order")
			}
			for _, seconds := range got {
				assert.GreaterOrEqual(t, seconds, 0.0)
				assert.Less(t, seconds, tc.duration)
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

// TestReferenceVideoFramesRequiresFFmpeg pins the behavior a build without
// ffmpeg has: the request fails with a message naming the missing binary
// instead of silently optimizing a prompt without the reference video.
func TestReferenceVideoFramesRequiresFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err == nil {
		t.Skip("ffmpeg is installed; the missing-binary path cannot be exercised")
	}
	_, err := sampleReferenceVideo(t.Context(), "/nonexistent/reference.mp4", 1)
	if err == nil {
		t.Fatal("expected an error when ffmpeg is missing")
	}
	assert.Contains(t, err.Error(), "ffmpeg")
}
