package maitoken

import (
	"io"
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

func newMAITokenContext(body string) (*gin.Context, *relaycommon.RelayInfo) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	info := &relaycommon.RelayInfo{
		ChannelMeta:     &relaycommon.ChannelMeta{ChannelBaseUrl: defaultBaseURL},
		TaskRelayInfo:   &relaycommon.TaskRelayInfo{},
		OriginModelName: "seedance-2.0-720p",
	}
	info.UpstreamModelName = "sd-2.0-720p"
	return c, info
}

func TestTaskAdaptorBuildsMAITokenRequestFromVolcengineVideoFields(t *testing.T) {
	c, info := newMAITokenContext(`{
		"model":"seedance-2.0-720p",
		"duration":5,
		"ratio":"16:9",
		"resolution":"720p",
		"content":[
			{"type":"text","text":"让人物参考动作视频自然转身"},
			{"type":"image_url","role":"reference_image","image_url":{"url":"https://example.com/person.png"}},
			{"type":"video_url","role":"reference_video","video_url":{"url":"https://example.com/action.mp4"}},
			{"type":"audio_url","role":"reference_audio","audio_url":{"url":"https://example.com/music.mp3"}}
		],
		"generate_audio":false,
		"seed":-1
	}`)
	defer common.CleanupBodyStorage(c)
	adaptor := &TaskAdaptor{}
	adaptor.Init(info)

	require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
	body, err := adaptor.BuildRequestBody(c, info)
	require.NoError(t, err)
	var request createRequest
	require.NoError(t, common.DecodeJson(body, &request))

	assert.Equal(t, "sd-2.0-720p", request.Model)
	assert.Equal(t, "5", request.Seconds)
	assert.Equal(t, "16:9", request.Ratio)
	assert.Equal(t, "720p", request.Resolution)
	require.NotNil(t, request.GenerateAudio)
	assert.False(t, *request.GenerateAudio)
	require.NotNil(t, request.Seed)
	assert.Equal(t, -1, *request.Seed)
	require.Len(t, request.Content, 4)
	assert.Equal(t, "text", request.Content[0].Type)
	assert.Equal(t, "reference_image", request.Content[1].Role)
	assert.Equal(t, "reference_video", request.Content[2].Role)
	assert.Equal(t, "reference_audio", request.Content[3].Role)
}

func TestTaskAdaptorAcceptsVolcengineContentInput(t *testing.T) {
	c, info := newMAITokenContext(`{
		"model":"seedance-2.0-720p",
		"content":[
			{"type":"text","text":"让人物自然微笑"},
			{"type":"image_url","image_url":{"url":"https://example.com/person.png"}}
		],
		"duration":5,
		"ratio":"9:16",
		"resolution":"720p"
	}`)
	defer common.CleanupBodyStorage(c)
	adaptor := &TaskAdaptor{}

	require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
	req, err := relaycommon.GetTaskRequest(c)
	require.NoError(t, err)
	assert.Equal(t, "让人物自然微笑", req.Prompt)
	assert.Equal(t, "9:16", req.AspectRatioValue())
}

func TestTaskAdaptorRejectsUnsupportedOrUnsafeParameters(t *testing.T) {
	tests := []struct {
		name string
		body string
		code string
	}{
		{
			name: "watermark",
			body: `{"model":"seedance-2.0-720p","content":[{"type":"text","text":"test"}],"duration":5,"ratio":"16:9","resolution":"720p","watermark":false}`,
			code: "unsupported_parameter",
		},
		{
			name: "duration",
			body: `{"model":"seedance-2.0-720p","content":[{"type":"text","text":"test"}],"duration":16,"ratio":"16:9","resolution":"720p"}`,
			code: "invalid_duration",
		},
		{
			name: "unsupported seconds",
			body: `{"model":"seedance-2.0-720p","content":[{"type":"text","text":"test"}],"duration":5,"ratio":"16:9","resolution":"720p","seconds":"5"}`,
			code: "unsupported_parameter",
		},
		{
			name: "explicit zero duration",
			body: `{"model":"seedance-2.0-720p","content":[{"type":"text","text":"test"}],"duration":0,"ratio":"16:9","resolution":"720p"}`,
			code: "invalid_duration",
		},
		{
			name: "video without image",
			body: `{"model":"seedance-2.0-720p","content":[{"type":"text","text":"test"},{"type":"video_url","role":"reference_video","video_url":{"url":"https://example.com/action.mp4"}}],"duration":5,"ratio":"16:9","resolution":"720p"}`,
			code: "invalid_content",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, info := newMAITokenContext(tt.body)
			defer common.CleanupBodyStorage(c)
			taskErr := (&TaskAdaptor{}).ValidateRequestAndSetAction(c, info)
			require.NotNil(t, taskErr)
			assert.Equal(t, tt.code, taskErr.Code)
		})
	}
}

func TestTaskAdaptorRejectsMissingCanonicalDuration(t *testing.T) {
	c, info := newMAITokenContext(`{"model":"seedance-2.0-720p","content":[{"type":"text","text":"test"}],"ratio":"16:9","resolution":"720p"}`)
	defer common.CleanupBodyStorage(c)

	taskErr := (&TaskAdaptor{}).ValidateRequestAndSetAction(c, info)
	require.NotNil(t, taskErr)
	assert.Equal(t, "missing_duration", taskErr.Code)
}

func TestTaskAdaptorKeepsUpstreamTaskIDPrivateAndNormalizesStatus(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Set("task_request", relaycommon.TaskSubmitReq{Duration: 5, Resolution: "720p", AspectRatio: "16:9"})
	info := &relaycommon.RelayInfo{
		TaskRelayInfo:   &relaycommon.TaskRelayInfo{PublicTaskID: "task_public"},
		OriginModelName: "seedance-2.0-720p",
	}
	resp := &http.Response{Body: io.NopCloser(strings.NewReader(`{"id":"task_upstream","status":"queued"}`))}

	upstreamID, _, taskErr := (&TaskAdaptor{}).DoResponse(c, resp, info)

	require.Nil(t, taskErr)
	assert.Equal(t, "task_upstream", upstreamID)
	assert.Contains(t, recorder.Body.String(), `"id":"task_public"`)
	assert.Contains(t, recorder.Body.String(), `"status":"queued"`)
	assert.NotContains(t, recorder.Body.String(), upstreamID)

	result, err := (&TaskAdaptor{}).ParseTaskResult([]byte(`{"id":"task_upstream","status":"completed","progress":100,"video_url":"https://cdn.example.com/video.mp4"}`))
	require.NoError(t, err)
	assert.Equal(t, string(model.TaskStatusSuccess), result.Status)
	assert.Empty(t, result.Url)
}

func TestConvertToOpenAIVideoUsesVolcengineTaskStatus(t *testing.T) {
	task := &model.Task{
		TaskID:    "task_public",
		Status:    model.TaskStatusInProgress,
		UpdatedAt: 123,
		Data:      []byte(`{"status":"processing"}`),
		Properties: model.Properties{
			UpstreamModelName: "sd-2.0-720p",
		},
		PrivateData: model.TaskPrivateData{
			VideoRequest: &model.VideoRequestSnapshot{
				Duration:   5,
				Ratio:      "16:9",
				Resolution: "720p",
			},
		},
	}

	data, err := (&TaskAdaptor{}).ConvertToOpenAIVideo(task)
	require.NoError(t, err)
	var video map[string]interface{}
	require.NoError(t, common.Unmarshal(data, &video))
	assert.Equal(t, "task_public", video["id"])
	assert.Equal(t, "processing", video["status"])
	assert.NotContains(t, video, "object")
	assert.NotContains(t, video, "duration")
	assert.NotContains(t, video, "ratio")
	assert.NotContains(t, video, "resolution")
	assert.NotContains(t, video, "completed_at")
}
