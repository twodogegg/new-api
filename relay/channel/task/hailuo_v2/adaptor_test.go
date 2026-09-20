package hailuov2

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newVideoContext(body string) (*gin.Context, *relaycommon.RelayInfo) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/videos", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	info := &relaycommon.RelayInfo{
		ChannelMeta:     &relaycommon.ChannelMeta{ChannelBaseUrl: "http://h3.example"},
		TaskRelayInfo:   &relaycommon.TaskRelayInfo{},
		OriginModelName: ModelName,
	}
	info.UpstreamModelName = ModelName
	return c, info
}

func TestTaskAdaptorCreatesUnifiedPublicTaskAndKeepsUpstreamIDPrivate(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	info := &relaycommon.RelayInfo{
		TaskRelayInfo:   &relaycommon.TaskRelayInfo{PublicTaskID: "task_public"},
		OriginModelName: ModelName,
	}
	resp := &http.Response{Body: io.NopCloser(strings.NewReader(`{"task_id":"424010985738629"}`))}

	upstreamID, _, taskErr := (&TaskAdaptor{}).DoResponse(c, resp, info)

	require.Nil(t, taskErr)
	require.Equal(t, "424010985738629", upstreamID)
	require.Contains(t, recorder.Body.String(), `"id":"task_public"`)
	require.Contains(t, recorder.Body.String(), `"status":"queued"`)
	require.NotContains(t, recorder.Body.String(), upstreamID)
}

func TestTaskAdaptorBuildsSecondSamplingRequest(t *testing.T) {
	adaptor := &TaskAdaptor{baseURL: "http://h3.example"}
	info := &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{OriginTaskID: "first-task"}}
	info.Action = constant.TaskActionSecondSampling
	url, err := adaptor.BuildRequestURL(info)
	require.NoError(t, err)
	require.Equal(t, "http://h3.example/v2/video_generation/first-task/second-sampling", url)
}

func TestTaskAdaptorBuildsContinuationRequest(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set("continuation_request", map[string]any{
		"content": []map[string]any{
			{"type": "text", "text": "人物走进咖啡馆"},
			{"type": "image_url", "role": "reference_image", "image_url": map[string]string{"url": "https://example.com/cafe.png"}},
		},
		"duration":            6,
		"reference_mode":      "append",
		"num_inference_steps": 20,
		"front":               true,
	})
	info := &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{OriginTaskID: "first-task"}}
	info.Action = constant.TaskActionContinuation

	adaptor := &TaskAdaptor{baseURL: "http://h3.example"}
	requestURL, err := adaptor.BuildRequestURL(info)
	require.NoError(t, err)
	require.Equal(t, "http://h3.example/v2/video_generation/first-task/continue", requestURL)

	body, err := adaptor.BuildRequestBody(c, info)
	require.NoError(t, err)
	data, err := io.ReadAll(body)
	require.NoError(t, err)
	require.JSONEq(t, `{"content":[{"type":"text","text":"人物走进咖啡馆"},{"type":"image_url","image_url":{"url":"https://example.com/cafe.png"},"role":"reference_image"}],"duration":6,"reference_mode":"append","num_inference_steps":20,"front":true}`, string(data))
}

func TestTaskAdaptorOmitsModelFromSecondSamplingUpstreamRequest(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set("second_sampling_request", map[string]any{
		"target_resolution": "2K",
		"dit_steps":         4,
		"scale":             2.0,
		"redraw":            "保真",
		"front":             true,
	})
	info := &relaycommon.RelayInfo{
		ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: ModelName},
		TaskRelayInfo:   &relaycommon.TaskRelayInfo{},
		OriginModelName: ModelName,
	}
	info.Action = constant.TaskActionSecondSampling
	body, err := (&TaskAdaptor{}).BuildRequestBody(c, info)
	require.NoError(t, err)
	data, err := io.ReadAll(body)
	require.NoError(t, err)
	require.JSONEq(t, `{"target_resolution":"2K","dit_steps":4,"scale":2,"redraw":"保真","front":true}`, string(data))
}

func TestTaskAdaptorFetchesAndParsesSucceededTask(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v2/query/video_generation/424010985738629", r.URL.Path)
		require.Equal(t, "Bearer secret", r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`{"task":{"id":"424010985738629","status":"succeeded","content":{"url":"https://example.com/video.mp4"},"usage":{"total_seconds":12,"input_seconds":7,"output_seconds":5,"input_image_count":6}}}`))
	}))
	defer server.Close()

	adaptor := &TaskAdaptor{}
	resp, err := adaptor.FetchTask(server.URL, "secret", map[string]any{"task_id": "424010985738629"}, "")
	require.NoError(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	result, err := adaptor.ParseTaskResult(body)

	require.NoError(t, err)
	require.Equal(t, string(model.TaskStatusSuccess), result.Status)
	require.Equal(t, "100%", result.Progress)
	require.Equal(t, "https://example.com/video.mp4", result.Url)
}

func TestTaskAdaptorCancelsTask(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodDelete, r.Method)
		require.Equal(t, "/v2/video_generation/424010985738629", r.URL.Path)
		require.Equal(t, "Bearer secret", r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`{"task_id":"424010985738629","action":"cancel","status":"cancelled"}`))
	}))
	defer server.Close()

	resp, err := (&TaskAdaptor{}).CancelTask(server.URL, "secret", "424010985738629", "")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestTaskAdaptorKeepsTaskPendingOnQueryError(t *testing.T) {
	_, err := (&TaskAdaptor{}).ParseTaskResult([]byte(`{"type":"error","error":{"type":"rate_limit_error","message":"rate limit","http_code":"429"}}`))

	require.Error(t, err)
}

func TestTaskAdaptorReservesWorstCaseReferenceInputCost(t *testing.T) {
	c, info := newVideoContext(`{}`)
	content := []relaycommon.VideoContentItem{{Type: "text", Text: "prompt"}, {
		Type: "video_url", VideoURL: &relaycommon.VideoMediaURL{URL: "https://example.com/ref.mp4"}, Role: "reference_video",
	}}
	for i := 0; i < 6; i++ {
		content = append(content, relaycommon.VideoContentItem{Type: "image_url", ImageURL: &relaycommon.VideoMediaURL{URL: "https://example.com/ref.png"}, Role: "reference_image"})
	}
	c.Set("task_request", relaycommon.TaskSubmitReq{Model: ModelName, Content: content, Resolution: "384P", Duration: 5, Ratio: "adaptive"})
	info.PriceData.ModelPrice = 0.13

	ratios := (&TaskAdaptor{}).EstimateBilling(c, info)

	require.InDelta(t, 5+15+0.04/0.13, ratios["billable_units"], 0.000001)
}

func TestTaskAdaptorSettlesFromUpstreamUsage(t *testing.T) {
	task := &model.Task{
		Data: []byte(`{"task":{"usage":{"total_seconds":12,"input_image_count":6}}}`),
		PrivateData: model.TaskPrivateData{BillingContext: &model.TaskBillingContext{
			ModelPrice: 0.13,
			GroupRatio: 2,
		}},
	}

	quota, clamp := (&TaskAdaptor{}).AdjustBillingOnCompleteChecked(task, &relaycommon.TaskInfo{})

	require.Equal(t, 1600000, quota)
	require.Nil(t, clamp)
}

func TestTaskAdaptorConvertsFailedTaskToUnifiedVideo(t *testing.T) {
	task := &model.Task{
		TaskID:     "task_public",
		Status:     model.TaskStatusFailure,
		Data:       []byte(`{"task":{"status":"failed","error":{"code":"1026","message":"sensitive content"}}}`),
		Properties: model.Properties{OriginModelName: ModelName},
	}

	data, err := (&TaskAdaptor{}).ConvertToOpenAIVideo(task)

	require.NoError(t, err)
	var response map[string]any
	require.NoError(t, common.Unmarshal(data, &response))
	errorBody, ok := response["error"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "failed", response["status"])
	require.Equal(t, "1026", errorBody["code"])
	require.Equal(t, "sensitive content", errorBody["message"])
}

func TestTaskAdaptorReturnsStoredProgressInUnifiedVideo(t *testing.T) {
	tests := []struct {
		name           string
		status         model.TaskStatus
		progress       string
		expectedStatus string
	}{
		{name: "排队进度为零", status: model.TaskStatusQueued, progress: "0%", expectedStatus: "queued"},
		{name: "生成进度为零", status: model.TaskStatusInProgress, progress: "0%", expectedStatus: "processing"},
		{name: "生成进度为百分之五十", status: model.TaskStatusInProgress, progress: "50%", expectedStatus: "processing"},
		{name: "生成成功", status: model.TaskStatusSuccess, progress: "100%", expectedStatus: "succeeded"},
		{name: "生成失败", status: model.TaskStatusFailure, progress: "100%", expectedStatus: "failed"},
		{name: "历史任务没有进度", status: model.TaskStatusInProgress, expectedStatus: "processing"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			task := &model.Task{
				TaskID:   "task_public",
				Status:   test.status,
				Progress: test.progress,
				Data:     []byte(`{"task":{"id":"upstream_private"}}`),
			}

			data, err := (&TaskAdaptor{}).ConvertToOpenAIVideo(task)

			require.NoError(t, err)
			var response map[string]any
			require.NoError(t, common.Unmarshal(data, &response))
			assert.Equal(t, task.TaskID, response["id"])
			assert.Equal(t, test.expectedStatus, response["status"])
			if test.progress == "" {
				assert.NotContains(t, response, "progress")
			} else {
				assert.Equal(t, test.progress, response["progress"])
			}
			assert.NotContains(t, string(data), "upstream_private")
		})
	}
}

func TestTaskAdaptorConvertsSucceededTaskToUnifiedVideo(t *testing.T) {
	task := &model.Task{
		TaskID:     "task_public",
		Status:     model.TaskStatusSuccess,
		Data:       []byte(`{"task":{"status":"succeeded"}}`),
		Properties: model.Properties{OriginModelName: ModelName},
	}

	data, err := (&TaskAdaptor{}).ConvertToOpenAIVideo(task)

	require.NoError(t, err)
	var response map[string]any
	require.NoError(t, common.Unmarshal(data, &response))
	require.Equal(t, "task_public", response["id"])
	require.Equal(t, "succeeded", response["status"])
	content, ok := response["content"].(map[string]any)
	require.True(t, ok)
	require.Contains(t, content["video_url"], "/v1/videos/task_public/content")
}

func TestTaskAdaptorBuildsLocalH3CreateRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := `{
		"model":"MiniMax-H3",
		"content":[
			{"type":"text","text":"一个男孩在海边打篮球"},
			{"type":"image_url","image_url":{"url":"https://example.com/first.png"},"role":"first_frame"}
		],
		"resolution":"480P",
		"duration":5,
		"ratio":"adaptive",
		"watermark":false,
		"num_inference_steps":4,
		"turbo":true,
		"lora_preset":"momo_face",
		"lora_strength":0.8,
		"new_upstream_parameter":{"future_option":"keep-me"}
	}`
	c, info := newVideoContext(body)

	adaptor := &TaskAdaptor{}
	adaptor.Init(info)
	require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
	requestURL, err := adaptor.BuildRequestURL(info)
	require.NoError(t, err)
	require.Equal(t, "http://h3.example/v2/video_generation", requestURL)

	requestBody, err := adaptor.BuildRequestBody(c, info)
	require.NoError(t, err)
	data, err := io.ReadAll(requestBody)
	require.NoError(t, err)

	require.JSONEq(t, body, string(data))
}

func TestTaskAdaptorPassesContinuationEnablementToH3(t *testing.T) {
	c, info := newVideoContext(`{
		"model":"MiniMax-H3",
		"content":[
			{"type":"text","text":"人物站在办公室里"},
			{"type":"image_url","role":"reference_image","image_url":{"url":"https://example.com/person.png"}}
		],
		"resolution":"768P",
		"duration":5,
		"ratio":"16:9",
		"enable_continuation":true
	}`)
	defer common.CleanupBodyStorage(c)

	adaptor := &TaskAdaptor{}
	adaptor.Init(info)
	require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))

	body, err := adaptor.BuildRequestBody(c, info)
	require.NoError(t, err)
	data, err := io.ReadAll(body)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"model":"MiniMax-H3",
		"content":[
			{"type":"text","text":"人物站在办公室里"},
			{"type":"image_url","role":"reference_image","image_url":{"url":"https://example.com/person.png"}}
		],
		"resolution":"768P","duration":5,"ratio":"16:9","enable_continuation":true
	}`, string(data))
}

func TestTaskAdaptorDoesNotInventH3Defaults(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, info := newVideoContext(`{
		"model":"MiniMax-H3",
		"content":[{"type":"text","text":"雨夜中的未来城市"}],
		"duration":5,
		"ratio":"16:9",
		"turbo":true
	}`)
	defer common.CleanupBodyStorage(c)

	adaptor := &TaskAdaptor{}
	adaptor.Init(info)
	require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))

	requestBody, err := adaptor.BuildRequestBody(c, info)
	require.NoError(t, err)
	data, err := io.ReadAll(requestBody)
	require.NoError(t, err)
	require.JSONEq(t, `{"model":"MiniMax-H3","content":[{"type":"text","text":"雨夜中的未来城市"}],"duration":5,"ratio":"16:9","turbo":true}`, string(data))
}

func TestTaskAdaptorAppliesChannelParamOverride(t *testing.T) {
	c, info := newVideoContext(`{
		"model":"MiniMax-H3",
		"content":[{"type":"text","text":"雨夜中的未来城市"}],
		"duration":5,
		"ratio":"16:9"
	}`)
	defer common.CleanupBodyStorage(c)
	info.ParamOverride = map[string]interface{}{"front": true}

	adaptor := &TaskAdaptor{}
	adaptor.Init(info)
	require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))

	requestBody, err := adaptor.BuildRequestBody(c, info)
	require.NoError(t, err)
	data, err := io.ReadAll(requestBody)
	require.NoError(t, err)
	require.JSONEq(t, `{"model":"MiniMax-H3","content":[{"type":"text","text":"雨夜中的未来城市"}],"duration":5,"ratio":"16:9","front":true}`, string(data))
}

func TestTaskAdaptorDoesNotRewriteGoldfishParameters(t *testing.T) {
	for _, body := range []string{
		`{"model":"h3-goldfish","content":[{"type":"text","text":"金鱼模型测试"}],"duration":5,"ratio":"16:9"}`,
		`{"model":"h3-goldfish","content":[{"type":"text","text":"金鱼模型测试"}],"duration":5,"ratio":"16:9","num_inference_steps":999,"sampling":{"num_inference_steps":-1}}`,
	} {
		gin.SetMode(gin.TestMode)
		c, info := newVideoContext(body)
		info.UpstreamModelName = GoldfishModelName
		defer common.CleanupBodyStorage(c)

		adaptor := &TaskAdaptor{}
		adaptor.Init(info)
		require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))

		requestBody, err := adaptor.BuildRequestBody(c, info)
		require.NoError(t, err)
		data, err := io.ReadAll(requestBody)
		require.NoError(t, err)
		require.JSONEq(t, body, string(data))
	}
}

func TestTaskAdaptorAcceptsSingularityModel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, info := newVideoContext(`{
		"model":"h3-singularity",
		"content":[{"type":"text","text":"奇异模型测试"}],
		"duration":5,
		"ratio":"16:9"
	}`)
	info.UpstreamModelName = SingularityModelName
	defer common.CleanupBodyStorage(c)

	adaptor := &TaskAdaptor{}
	adaptor.Init(info)
	require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
}

func TestTaskAdaptorPreservesNativeH3Sampling(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, info := newVideoContext(`{
		"model":"MiniMax-H3",
		"content":[{"type":"text","text":"雨夜中的未来城市"}],
		"duration":5,
		"ratio":"16:9",
		"sampling":{"num_inference_steps":4,"turbo":true,"momo_face":true,"momo_face_strength":0.8}
	}`)
	defer common.CleanupBodyStorage(c)

	adaptor := &TaskAdaptor{}
	adaptor.Init(info)
	require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))

	requestBody, err := adaptor.BuildRequestBody(c, info)
	require.NoError(t, err)
	data, err := io.ReadAll(requestBody)
	require.NoError(t, err)
	require.JSONEq(t, `{"model":"MiniMax-H3","content":[{"type":"text","text":"雨夜中的未来城市"}],"duration":5,"ratio":"16:9","sampling":{"num_inference_steps":4,"turbo":true,"momo_face":true,"momo_face_strength":0.8}}`, string(data))
}

func TestTaskAdaptorParsesH3ProcessingProgress(t *testing.T) {
	tests := []struct {
		name     string
		progress string
		expected string
	}{
		{name: "zero percent", progress: `"progress":{"stage":"initializing","percent":0},`, expected: "0%"},
		{name: "positive percent", progress: `"progress":{"stage":"sampling","percent":57},`, expected: "57%"},
		{name: "missing percent", progress: `"progress":{"stage":"initializing"},`, expected: "30%"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := (&TaskAdaptor{}).ParseTaskResult([]byte(`{"task":{"id":"upstream-task","status":"processing",` + test.progress + `"duration":10}}`))

			require.NoError(t, err)
			require.Equal(t, string(model.TaskStatusInProgress), result.Status)
			require.Equal(t, test.expected, result.Progress)
		})
	}
}

func TestTaskAdaptorParsesH3QueuedProgress(t *testing.T) {
	result, err := (&TaskAdaptor{}).ParseTaskResult([]byte(`{
		"task":{"id":"upstream-task","status":"queued","progress":{"stage":"queued","percent":0,"current_step":0,"total_steps":50}}
	}`))

	require.NoError(t, err)
	require.Equal(t, string(model.TaskStatusQueued), result.Status)
	require.Equal(t, "0%", result.Progress)
}

func TestTaskAdaptorDefersH3CapabilityValidationToUpstream(t *testing.T) {
	tests := []struct {
		name string
		body string
		code string
	}{
		{
			name: "duration is bounded before billing",
			body: `{"model":"MiniMax-H3","content":[{"type":"text","text":"prompt"}],"resolution":"384P","duration":16,"ratio":"16:9"}`,
			code: "invalid_duration",
		},
		{
			name: "text generation requires explicit ratio",
			body: `{"model":"MiniMax-H3","content":[{"type":"text","text":"prompt"}],"resolution":"384P","duration":5,"ratio":"adaptive"}`,
			code: "invalid_ratio",
		},
		{
			name: "reference audio cannot be used alone",
			body: `{"model":"MiniMax-H3","content":[{"type":"text","text":"prompt"},{"type":"audio_url","audio_url":{"url":"https://example.com/ref.mp3"},"role":"reference_audio"}],"resolution":"384P","duration":5,"ratio":"adaptive"}`,
			code: "invalid_content",
		},
		{
			name: "callback is not part of the public format",
			body: `{"model":"MiniMax-H3","content":[{"type":"text","text":"prompt"}],"resolution":"384P","duration":5,"ratio":"16:9","callback_url":"https://example.com/callback"}`,
			code: "unsupported_parameter",
		},
		{
			name: "seed is not supported",
			body: `{"model":"MiniMax-H3","content":[{"type":"text","text":"prompt"}],"resolution":"384P","duration":5,"ratio":"16:9","seed":42}`,
			code: "unsupported_parameter",
		},
		{
			name: "frame and reference inputs are mutually exclusive",
			body: `{"model":"MiniMax-H3","content":[{"type":"text","text":"prompt"},{"type":"image_url","image_url":{"url":"https://example.com/first.png"},"role":"first_frame"},{"type":"image_url","image_url":{"url":"https://example.com/ref.png"},"role":"reference_image"}],"resolution":"384P","duration":5,"ratio":"adaptive"}`,
			code: "invalid_content",
		},
		{
			name: "continuation requires reference media",
			body: `{"model":"MiniMax-H3","content":[{"type":"text","text":"prompt"}],"resolution":"384P","duration":5,"ratio":"16:9","enable_continuation":true}`,
			code: "invalid_continuation",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c, info := newVideoContext(test.body)
			adaptor := &TaskAdaptor{}
			adaptor.Init(info)

			require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
		})
	}
}

func TestTaskAdaptorAcceptsLongMiniMaxH3Prompt(t *testing.T) {
	c, info := newVideoContext(`{"model":"MiniMax-H3","content":[{"type":"text","text":"` + strings.Repeat("x", 7001) + `"}],"resolution":"384P","duration":5,"ratio":"16:9"}`)
	defer common.CleanupBodyStorage(c)

	adaptor := &TaskAdaptor{}
	adaptor.Init(info)

	require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
}

func TestTaskAdaptorDefersH3ExtensionValidationToUpstream(t *testing.T) {
	tests := []struct {
		name          string
		body          string
		code          string
		upstreamModel string
	}{
		{
			name: "unsupported resolution",
			body: `{"model":"MiniMax-H3","content":[{"type":"text","text":"prompt"}],"resolution":"2K","duration":5,"ratio":"16:9"}`,
			code: "invalid_resolution",
		},
		{
			name: "watermark must be false",
			body: `{"model":"MiniMax-H3","content":[{"type":"text","text":"prompt"}],"resolution":"384P","duration":5,"ratio":"16:9","watermark":true}`,
			code: "unsupported_parameter",
		},
		{
			name: "frame requires adaptive ratio",
			body: `{"model":"MiniMax-H3","content":[{"type":"text","text":"prompt"},{"type":"image_url","role":"first_frame","image_url":{"url":"https://example.com/first.png"}}],"resolution":"384P","duration":5,"ratio":"16:9"}`,
			code: "invalid_ratio",
		},
		{
			name: "turbo requires four steps",
			body: `{"model":"MiniMax-H3","content":[{"type":"text","text":"prompt"}],"resolution":"384P","duration":5,"ratio":"16:9","num_inference_steps":9,"turbo":true}`,
			code: "invalid_turbo",
		},
		{
			name: "steps are capped",
			body: `{"model":"MiniMax-H3","content":[{"type":"text","text":"prompt"}],"resolution":"384P","duration":5,"ratio":"16:9","num_inference_steps":51}`,
			code: "invalid_num_inference_steps",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c, info := newVideoContext(test.body)
			if test.upstreamModel != "" {
				info.UpstreamModelName = test.upstreamModel
			}
			defer common.CleanupBodyStorage(c)
			adaptor := &TaskAdaptor{}
			adaptor.Init(info)

			require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
		})
	}
}

func TestTaskAdaptorGetModelListIncludesH3Models(t *testing.T) {
	models := (&TaskAdaptor{}).GetModelList()

	require.Contains(t, models, ModelName)
	require.Contains(t, models, GoldfishModelName)
	require.Contains(t, models, SingularityModelName)
}
