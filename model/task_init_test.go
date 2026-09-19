package model

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInitTaskStoresVideoUpstreamKey(t *testing.T) {
	for _, channelType := range []int{
		constant.ChannelTypeOpenAI,
		constant.ChannelTypeSora,
		constant.ChannelTypeDoubaoVideo,
		constant.ChannelTypeVolcEngine,
		constant.ChannelTypeMAIToken,
		constant.ChannelTypeNoToken,
		constant.ChannelTypeMiniMax,
	} {
		t.Run(constant.GetChannelTypeName(channelType), func(t *testing.T) {
			task := InitTask(constant.TaskPlatform("video"), &relaycommon.RelayInfo{
				ChannelMeta:   &relaycommon.ChannelMeta{ChannelType: channelType, ApiKey: "selected-key"},
				TaskRelayInfo: &relaycommon.TaskRelayInfo{},
			})

			assert.Equal(t, "selected-key", task.PrivateData.Key)
		})
	}
}

func TestInitTaskStoresModelNameForTaskLogFiltering(t *testing.T) {
	task := InitTask(constant.TaskPlatform("video"), &relaycommon.RelayInfo{
		OriginModelName: "MiniMax-H3",
		ChannelMeta:     &relaycommon.ChannelMeta{},
		TaskRelayInfo:   &relaycommon.TaskRelayInfo{},
	})

	require.Equal(t, "MiniMax-H3", task.ModelName)
}

func TestOpenAIVideoCompletedAtOnlyForTerminalStatus(t *testing.T) {
	for _, status := range []TaskStatus{TaskStatusQueued, TaskStatusInProgress} {
		video := (&Task{Status: status, UpdatedAt: 123}).ToOpenAIVideo()
		assert.Zero(t, video.CompletedAt)
	}
	for _, status := range []TaskStatus{TaskStatusSuccess, TaskStatusFailure} {
		video := (&Task{Status: status, UpdatedAt: 123}).ToOpenAIVideo()
		assert.Equal(t, int64(123), video.CompletedAt)
	}
}

func TestFailedTaskDoesNotExposeFailureReasonAsVideoURL(t *testing.T) {
	video := (&Task{
		TaskID:     "task_public",
		Status:     TaskStatusFailure,
		FailReason: "generation failed",
	}).ToOpenAIVideo()

	assert.Empty(t, video.VideoURL)
	assert.Nil(t, video.Metadata)
}

func TestNewVideoRequestSnapshotRetainsPromptAndRedactsSignedMediaURL(t *testing.T) {
	generateAudio := false
	enableContinuation := true
	seed := 42
	snapshot := NewVideoRequestSnapshot("seedance-2.0-mini", relaycommon.TaskSubmitReq{
		Prompt:             "镜头从人物面部缓慢推进，保留原始提示词。",
		Duration:           4,
		AspectRatio:        "16:9",
		Resolution:         "720p",
		GenerateAudio:      &generateAudio,
		EnableContinuation: &enableContinuation,
		Seed:               &seed,
		Content: []relaycommon.VideoContentItem{
			{Type: "text", Text: "镜头从人物面部缓慢推进，保留原始提示词。"},
			{
				Type:     "image_url",
				Role:     "reference_image",
				ImageURL: &relaycommon.VideoMediaURL{URL: "https://cdn.example.com/input.png?X-Amz-Signature=secret"},
			},
		},
	})

	assert.Equal(t, "镜头从人物面部缓慢推进，保留原始提示词。", snapshot.Prompt)
	assert.Equal(t, "seedance-2.0-mini", snapshot.Model)
	assert.Equal(t, 4, snapshot.Duration)
	assert.False(t, *snapshot.GenerateAudio)
	assert.True(t, *snapshot.EnableContinuation)
	assert.Equal(t, 42, *snapshot.Seed)
	assert.Len(t, snapshot.Content, 2)
	assert.Equal(t, "镜头从人物面部缓慢推进，保留原始提示词。", snapshot.Content[0].Text)
	assert.NotContains(t, snapshot.Content[1].URL, "secret")
}

func TestNewVideoRequestSnapshotOmitsEmbeddedMedia(t *testing.T) {
	embeddedMedia := "DATA:image/png;base64," + strings.Repeat("QUJD", 300)
	snapshot := NewVideoRequestSnapshot("seedance-2.0-mini", relaycommon.TaskSubmitReq{
		Content: []relaycommon.VideoContentItem{{
			Type:     "image_url",
			ImageURL: &relaycommon.VideoMediaURL{URL: embeddedMedia},
		}},
	})

	require.Len(t, snapshot.Content, 2)
	assert.Contains(t, snapshot.Content[1].URL, "base64 data omitted")
	assert.NotContains(t, snapshot.Content[1].URL, "QUJD")
}
