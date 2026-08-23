package notoken

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	taskcommon "github.com/QuantumNous/new-api/relay/channel/task/taskcommon"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newNoTokenContext(body string) (*gin.Context, *relaycommon.RelayInfo) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	info := &relaycommon.RelayInfo{
		ChannelMeta:     &relaycommon.ChannelMeta{ChannelBaseUrl: defaultBaseURL},
		TaskRelayInfo:   &relaycommon.TaskRelayInfo{},
		OriginModelName: "seedance-2.0-mini",
	}
	info.UpstreamModelName = "seedance-2.0-mini"
	return c, info
}

func TestTaskAdaptorBuildsNoTokenRequest(t *testing.T) {
	c, info := newNoTokenContext(`{
		"model":"seedance-2.0-mini",
		"duration":5,
		"ratio":"16:9",
		"resolution":"720p",
		"content":[
			{"type":"text","text":"让人物自然转身"},
			{"type":"image_url","role":"reference_image","image_url":{"url":"https://example.com/person.png"}}
		],
		"seed":123,
		"guidance_scale":7.5,
		"watermark":false
	}`)
	defer common.CleanupBodyStorage(c)
	adaptor := &TaskAdaptor{}
	adaptor.Init(info)

	require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
	body, err := adaptor.BuildRequestBody(c, info)
	require.NoError(t, err)
	var request createRequest
	require.NoError(t, common.DecodeJson(body, &request))

	assert.Equal(t, "seedance-2.0-mini", request.Model)
	assert.Equal(t, 5, request.Duration)
	assert.Equal(t, "16:9", request.Ratio)
	assert.Equal(t, "720p", request.Resolution)
	require.NotNil(t, request.Seed)
	assert.Equal(t, 123, *request.Seed)
	require.NotNil(t, request.GuidanceScale)
	assert.Equal(t, 7.5, *request.GuidanceScale)
	require.NotNil(t, request.Watermark)
	assert.False(t, *request.Watermark)
	require.Len(t, request.Content, 2)
	assert.Equal(t, "text", request.Content[0].Type)
	assert.Equal(t, "让人物自然转身", request.Content[0].Text)
	require.NotNil(t, request.Content[1].ImageURL)
	assert.Equal(t, "https://example.com/person.png", request.Content[1].ImageURL.URL)
	var upstreamBody map[string]interface{}
	requestData, err := common.Marshal(request)
	require.NoError(t, err)
	require.NoError(t, common.Unmarshal(requestData, &upstreamBody))
	content := upstreamBody["content"].([]interface{})
	assert.NotContains(t, content[1].(map[string]interface{}), "role")
}

func TestTaskAdaptorRejectsUnsupportedModelAndMedia(t *testing.T) {
	tests := []struct {
		name  string
		body  string
		model string
		code  string
	}{
		{
			name:  "model",
			body:  `{"model":"seedance-2.0-mini","content":[{"type":"text","text":"test"}],"duration":5,"ratio":"16:9","resolution":"720p"}`,
			model: "unknown",
			code:  "unsupported_model",
		},
		{
			name:  "invalid image role",
			body:  `{"model":"seedance-2.0-mini","content":[{"type":"text","text":"test"},{"type":"image_url","role":"unsupported","image_url":{"url":"https://example.com/reference.png"}}],"duration":5,"ratio":"16:9","resolution":"720p"}`,
			model: "seedance-2.0-mini",
			code:  "invalid_content",
		},
		{
			name:  "unsupported video reference",
			body:  `{"model":"seedance-2.0-mini","content":[{"type":"text","text":"test"},{"type":"video_url","role":"reference_video","video_url":{"url":"https://example.com/reference.mp4"}}],"duration":5,"ratio":"16:9","resolution":"720p"}`,
			model: "seedance-2.0-mini",
			code:  "invalid_content",
		},
		{
			name:  "unsupported audio reference",
			body:  `{"model":"seedance-2.0-mini","content":[{"type":"text","text":"test"},{"type":"audio_url","role":"reference_audio","audio_url":{"url":"https://example.com/reference.mp3"}}],"duration":5,"ratio":"16:9","resolution":"720p"}`,
			model: "seedance-2.0-mini",
			code:  "invalid_content",
		},
		{
			name:  "unsupported generate audio",
			body:  `{"model":"seedance-2.0-mini","content":[{"type":"text","text":"test"}],"duration":5,"ratio":"16:9","resolution":"720p","generate_audio":false}`,
			model: "seedance-2.0-mini",
			code:  "unsupported_parameter",
		},
		{
			name:  "unsupported first frame",
			body:  `{"model":"seedance-2.0-mini","content":[{"type":"text","text":"test"},{"type":"image_url","role":"first_frame","image_url":{"url":"https://example.com/first.png"}}],"duration":5,"ratio":"16:9","resolution":"720p"}`,
			model: "seedance-2.0-mini",
			code:  "unsupported_parameter",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c, info := newNoTokenContext(test.body)
			defer common.CleanupBodyStorage(c)
			info.UpstreamModelName = test.model
			taskErr := (&TaskAdaptor{}).ValidateRequestAndSetAction(c, info)
			require.NotNil(t, taskErr)
			assert.Equal(t, test.code, taskErr.Code)
		})
	}
}

func TestTaskAdaptorUsesNoTokenTaskEndpoints(t *testing.T) {
	adaptor := &TaskAdaptor{baseURL: "https://notoken.example"}
	requestURL, err := adaptor.BuildRequestURL(nil)
	require.NoError(t, err)
	assert.Equal(t, "https://notoken.example"+taskPath, requestURL)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, taskPath+"/task_123", r.URL.Path)
		assert.Equal(t, "Bearer secret", r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`{"id":"task_123","status":"queued"}`))
	}))
	defer server.Close()

	response, err := adaptor.FetchTask(server.URL, "secret", map[string]any{"task_id": "task_123"}, "")
	require.NoError(t, err)
	defer response.Body.Close()
	_, err = io.ReadAll(response.Body)
	require.NoError(t, err)
}

func TestTaskAdaptorParsesNoTokenResultAndConvertsVideo(t *testing.T) {
	result, err := (&TaskAdaptor{}).ParseTaskResult([]byte(`{
		"id":"task_upstream",
		"status":"succeeded",
		"content":{"video_url":"https://cdn.example.com/output.mp4"}
	}`))
	require.NoError(t, err)
	assert.Equal(t, string(model.TaskStatusSuccess), result.Status)
	assert.Equal(t, "https://cdn.example.com/output.mp4", result.Url)

	task := &model.Task{
		TaskID:    "task_public",
		Status:    model.TaskStatusSuccess,
		CreatedAt: 100,
		UpdatedAt: 120,
		Data:      []byte(`{"status":"succeeded","content":{"video_url":"https://cdn.example.com/output.mp4"}}`),
		PrivateData: model.TaskPrivateData{
			VideoRequest: &model.VideoRequestSnapshot{Duration: 5, Ratio: "16:9", Resolution: "720p"},
		},
	}
	data, err := (&TaskAdaptor{}).ConvertToOpenAIVideo(task)
	require.NoError(t, err)
	var video map[string]interface{}
	require.NoError(t, common.Unmarshal(data, &video))
	assert.Equal(t, "task_public", video["id"])
	assert.Equal(t, "succeeded", video["status"])
	content, ok := video["content"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, taskcommon.BuildProxyURL("task_public"), content["video_url"])
	assert.NotContains(t, video, "object")
	assert.NotContains(t, video, "model")
	assert.NotContains(t, video, "duration")
	assert.NotContains(t, video, "ratio")
	assert.NotContains(t, video, "resolution")
	assert.NotContains(t, video, "task_id")
	assert.NotContains(t, video, "seconds")
	assert.NotContains(t, video, "size")
	assert.NotContains(t, video, "aspect_ratio")
}
