package doubao

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConvertToRequestPayloadSupportsVideoGenerationsFields(t *testing.T) {
	payload, err := (&TaskAdaptor{}).convertToRequestPayload(&relaycommon.TaskSubmitReq{
		Model:       "doubao-seedance-2.0",
		Prompt:      "edit the video",
		Video:       "https://example.com/reference.mp4",
		Duration:    5,
		Resolution:  "720p",
		AspectRatio: "16:9",
	})
	require.NoError(t, err)
	require.NotNil(t, payload.Duration)
	assert.Equal(t, 5, int(*payload.Duration))
	assert.Equal(t, "720p", payload.Resolution)
	assert.Equal(t, "16:9", payload.Ratio)
	require.Len(t, payload.Content, 2)
	assert.Equal(t, "video_url", payload.Content[0].Type)
	require.NotNil(t, payload.Content[0].VideoURL)
	assert.Equal(t, "https://example.com/reference.mp4", payload.Content[0].VideoURL.URL)
}

func newDoubaoContext(body string) (*gin.Context, *relaycommon.RelayInfo) {
	request := httptest.NewRequest(http.MethodPost, "/v1/videos", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = request
	return c, &relaycommon.RelayInfo{
		TaskRelayInfo:   &relaycommon.TaskRelayInfo{},
		OriginModelName: "doubao-seedance-2-0-260128",
	}
}

func TestValidateRequestNormalizesLegacyMetadataForBillingAndConversion(t *testing.T) {
	c, info := newDoubaoContext(`{
		"model":"seedance","prompt":"test",
		"metadata":{
			"duration":15,
			"resolution":"1080p",
			"ratio":"16:9",
			"generate_audio":false,
			"content":[{"type":"video_url","video_url":{"url":"https://example.com/reference.mp4"}}]
		}
	}`)
	defer common.CleanupBodyStorage(c)
	adaptor := &TaskAdaptor{}

	require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
	req, err := relaycommon.GetTaskRequest(c)
	require.NoError(t, err)
	assert.Equal(t, 15, req.DurationSeconds())
	assert.Equal(t, "1080p", req.Resolution)
	assert.Equal(t, "16:9", req.AspectRatioValue())
	require.NotNil(t, req.GenerateAudio)
	assert.False(t, *req.GenerateAudio)
	require.Len(t, req.VideoURLs(), 1)

	ratios := adaptor.EstimateBilling(c, info)
	assert.InDelta(t, 31.0/46.0, ratios["video_input"], 0.000001)
	payload, err := adaptor.convertToRequestPayload(&req)
	require.NoError(t, err)
	require.NotNil(t, payload.Duration)
	assert.Equal(t, 15, int(*payload.Duration))
	assert.Equal(t, "1080p", payload.Resolution)
	require.Len(t, payload.Content, 2)
}

func TestValidateRequestRejectsMetadataFramesBillingBypass(t *testing.T) {
	c, info := newDoubaoContext(`{"model":"seedance","prompt":"test","metadata":{"frames":300}}`)
	defer common.CleanupBodyStorage(c)

	taskErr := (&TaskAdaptor{}).ValidateRequestAndSetAction(c, info)

	require.NotNil(t, taskErr)
	assert.Equal(t, http.StatusBadRequest, taskErr.StatusCode)
	assert.Equal(t, "invalid_metadata", taskErr.Code)
	assert.Contains(t, taskErr.Message, "metadata.frames")
}

func TestTopLevelDurationCannotBeOverriddenByMetadata(t *testing.T) {
	c, info := newDoubaoContext(`{
		"model":"seedance","prompt":"test","duration":5,
		"metadata":{"duration":15,"resolution":"1080p"}
	}`)
	defer common.CleanupBodyStorage(c)
	adaptor := &TaskAdaptor{}

	require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
	req, err := relaycommon.GetTaskRequest(c)
	require.NoError(t, err)
	payload, err := adaptor.convertToRequestPayload(&req)
	require.NoError(t, err)
	require.NotNil(t, payload.Duration)
	assert.Equal(t, 5, int(*payload.Duration))
}

func TestTopLevelContentCannotBeOverriddenByMetadata(t *testing.T) {
	c, info := newDoubaoContext(`{
		"model":"seedance","prompt":"test",
		"content":[{"type":"image_url","image_url":{"url":"https://example.com/top.png"}}],
		"metadata":{"content":[{"type":"image_url","image_url":{"url":"https://example.com/metadata.png"}}]}
	}`)
	defer common.CleanupBodyStorage(c)
	adaptor := &TaskAdaptor{}

	require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
	req, err := relaycommon.GetTaskRequest(c)
	require.NoError(t, err)
	payload, err := adaptor.convertToRequestPayload(&req)
	require.NoError(t, err)
	require.Len(t, payload.Content, 2)
	require.NotNil(t, payload.Content[0].ImageURL)
	assert.Equal(t, "https://example.com/top.png", payload.Content[0].ImageURL.URL)
	data, err := common.Marshal(payload)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "metadata.png")
}

func TestValidateRequestRejectsExplicitZeroDuration(t *testing.T) {
	for _, body := range []string{
		`{"model":"seedance","prompt":"test","duration":0}`,
		`{"model":"seedance","prompt":"test","seconds":"0"}`,
		`{"model":"seedance","prompt":"test","metadata":{"duration":0}}`,
	} {
		c, info := newDoubaoContext(body)
		taskErr := (&TaskAdaptor{}).ValidateRequestAndSetAction(c, info)
		common.CleanupBodyStorage(c)

		require.NotNil(t, taskErr)
		assert.Equal(t, "invalid_duration", taskErr.Code)
	}
}

func TestValidateRequestRejectsOversizedMetadataDuration(t *testing.T) {
	c, info := newDoubaoContext(`{"model":"seedance","prompt":"test","metadata":{"duration":999999}}`)
	defer common.CleanupBodyStorage(c)

	taskErr := (&TaskAdaptor{}).ValidateRequestAndSetAction(c, info)

	require.NotNil(t, taskErr)
	assert.Equal(t, http.StatusBadRequest, taskErr.StatusCode)
	assert.Equal(t, "invalid_duration", taskErr.Code)
}

func TestConvertToOpenAIVideoCompletedAtOnlyForTerminalStatus(t *testing.T) {
	adaptor := &TaskAdaptor{}
	for _, status := range []model.TaskStatus{model.TaskStatusQueued, model.TaskStatusInProgress} {
		data, err := adaptor.ConvertToOpenAIVideo(&model.Task{Status: status, UpdatedAt: 123, Data: []byte(`{}`)})
		require.NoError(t, err)
		assert.NotContains(t, string(data), "completed_at")
	}
	for _, status := range []model.TaskStatus{model.TaskStatusSuccess, model.TaskStatusFailure} {
		data, err := adaptor.ConvertToOpenAIVideo(&model.Task{Status: status, UpdatedAt: 123, Data: []byte(`{}`)})
		require.NoError(t, err)
		assert.Contains(t, string(data), `"completed_at":123`)
	}
}

func TestEstimateBillingDetectsUnifiedVideoReference(t *testing.T) {
	c, _ := gin.CreateTestContext(nil)
	c.Set("task_request", relaycommon.TaskSubmitReq{
		ReferenceVideos: []string{"https://example.com/reference.mp4"},
		Resolution:      "1080p",
	})

	ratios := (&TaskAdaptor{}).EstimateBilling(c, &relaycommon.RelayInfo{
		OriginModelName: "doubao-seedance-2-0-260128",
	})

	assert.InDelta(t, 31.0/46.0, ratios["video_input"], 0.000001)
}
