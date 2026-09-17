package common

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	rootcommon "github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSanitizeURLForLogMasksSensitiveQueryValues(t *testing.T) {
	rawURL := "https://example.test/v1beta/models/gemini:streamGenerateContent?alt=sse&key=sk-secret&access_token=ya29-secret&api-version=2024-02-01"

	got := SanitizeURLForLog(rawURL)

	assert.NotContains(t, got, "sk-secret")
	assert.NotContains(t, got, "ya29-secret")
	parsedURL, err := url.Parse(got)
	require.NoError(t, err)
	query := parsedURL.Query()
	assert.Equal(t, "***masked***", query.Get("key"))
	assert.Equal(t, "***masked***", query.Get("access_token"))
	assert.Equal(t, "sse", query.Get("alt"))
	assert.Equal(t, "2024-02-01", query.Get("api-version"))
}

func TestSanitizeURLForLogMasksAWSAndSecretLikeQueryKeys(t *testing.T) {
	rawURL := "https://example.test/path?X-Amz-Credential=credential&X-Amz-Signature=signature&session_token=session&client_secret=secret&model=gpt-test"

	got := SanitizeURLForLog(rawURL)

	assert.NotContains(t, got, "X-Amz-Credential=credential")
	assert.NotContains(t, got, "X-Amz-Signature=signature")
	assert.NotContains(t, got, "session_token=session")
	assert.NotContains(t, got, "client_secret=secret")
	parsedURL, err := url.Parse(got)
	require.NoError(t, err)
	query := parsedURL.Query()
	assert.Equal(t, "***masked***", query.Get("X-Amz-Credential"))
	assert.Equal(t, "***masked***", query.Get("X-Amz-Signature"))
	assert.Equal(t, "***masked***", query.Get("session_token"))
	assert.Equal(t, "***masked***", query.Get("client_secret"))
	assert.Equal(t, "gpt-test", query.Get("model"))
}

func TestSanitizeURLForLogKeepsURLWithoutSensitiveQuery(t *testing.T) {
	rawURL := "https://example.test/v1/chat/completions?api-version=2024-02-01&alt=sse"

	got := SanitizeURLForLog(rawURL)

	assert.Equal(t, rawURL, got)
}

func TestSanitizeURLsForLogMasksCredentialsEmbeddedInErrorMessage(t *testing.T) {
	message := "upstream request failed: https://example.test/video?X-Amz-Signature=temporary-signature&part=1"

	got := SanitizeURLsForLog(message)

	assert.NotContains(t, got, "temporary-signature")
	assert.Contains(t, got, "part=1")
}

func TestSanitizeURLForLogRemovesUserInfoAndFragment(t *testing.T) {
	rawURL := "https://user:password@example.test/path?part=1#access_token=fragment-secret"

	got := SanitizeURLForLog(rawURL)

	assert.Equal(t, "https://example.test/path?part=1", got)
	assert.NotContains(t, got, "user")
	assert.NotContains(t, got, "password")
	assert.NotContains(t, got, "fragment-secret")
}

func TestSanitizeLogTextMasksBearerCredentials(t *testing.T) {
	message := "upstream rejected Authorization: Bearer first-secret; retry with bearer second-secret"

	got := SanitizeLogText(message)

	assert.NotContains(t, got, "first-secret")
	assert.NotContains(t, got, "second-secret")
	assert.Contains(t, got, "Authorization: Bearer ***masked***")
	assert.Contains(t, got, "bearer ***masked***")
}

func TestValidateMultipartDirectNormalizesImageField(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := strings.NewReader(`{"model":"wan2.7-i2v","prompt":"animate","image":" https://example.com/first.png "}`)
	request := httptest.NewRequest(http.MethodPost, "/v1/video/generations", body)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = request
	info := &RelayInfo{
		TaskRelayInfo: &TaskRelayInfo{},
	}

	taskErr := ValidateMultipartDirect(context, info)

	require.Nil(t, taskErr)
	storedReq, err := GetTaskRequest(context)
	require.NoError(t, err)
	require.Equal(t, []string{"https://example.com/first.png"}, storedReq.Images)
	require.Equal(t, constant.TaskActionGenerate, info.Action)
}

func TestValidateVolcengineVideoRequestAcceptsCanonicalContent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := strings.NewReader(`{
		"model":"seedance-2.0-720p",
		"duration":5,
		"ratio":"16:9",
		"resolution":"720p",
		"content":[
			{"type":"text","text":"animate"},
			{"type":"image_url","role":"reference_image","image_url":{"url":"https://example.com/person.png"}},
			{"type":"video_url","role":"reference_video","video_url":{"url":"https://example.com/action.mp4"}}
		],
		"generate_audio":false
	}`)
	request := httptest.NewRequest(http.MethodPost, "/v1/videos", body)
	request.Header.Set("Content-Type", "application/json")
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = request
	defer rootcommon.CleanupBodyStorage(context)
	info := &RelayInfo{TaskRelayInfo: &TaskRelayInfo{}}

	taskErr := ValidateVolcengineVideoRequest(context, info)

	require.Nil(t, taskErr)
	storedReq, err := GetTaskRequest(context)
	require.NoError(t, err)
	require.NotNil(t, storedReq.GenerateAudio)
	assert.False(t, *storedReq.GenerateAudio)
	assert.Equal(t, "animate", storedReq.Prompt)
	require.Len(t, storedReq.Content, 3)
	assert.Equal(t, "16:9", storedReq.Ratio)
	assert.Equal(t, constant.TaskActionGenerate, info.Action)
}

func TestValidateVolcengineVideoRequestAcceptsH3LoraFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	request := httptest.NewRequest(http.MethodPost, "/v1/videos", strings.NewReader(`{
		"model":"MiniMax-H3",
		"content":[{"type":"text","text":"a realistic portrait"}],
		"duration":5,
		"ratio":"16:9",
		"lora_preset":"momo_face",
		"lora_strength":0.8
	}`))
	request.Header.Set("Content-Type", "application/json")
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = request
	defer rootcommon.CleanupBodyStorage(context)

	info := &RelayInfo{TaskRelayInfo: &TaskRelayInfo{}, ChannelMeta: &ChannelMeta{UpstreamModelName: constant.MiniMaxH3ModelName}}
	taskErr := ValidateVolcengineVideoRequest(context, info)

	require.Nil(t, taskErr)
	storedReq, err := GetTaskRequest(context)
	require.NoError(t, err)
	assert.Equal(t, "momo_face", storedReq.LoraPreset)
	require.NotNil(t, storedReq.LoraStrength)
	assert.InDelta(t, 0.8, *storedReq.LoraStrength, 0.000001)
}

func TestValidateVolcengineVideoRequestAcceptsH3Sampling(t *testing.T) {
	gin.SetMode(gin.TestMode)
	request := httptest.NewRequest(http.MethodPost, "/v1/videos", strings.NewReader(`{
		"model":"MiniMax-H3",
		"content":[{"type":"text","text":"animate"}],
		"duration":5,
		"ratio":"16:9",
		"sampling":{"num_inference_steps":6,"turbo":true,"momo_face":true,"momo_face_strength":0.8}
	}`))
	request.Header.Set("Content-Type", "application/json")
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = request
	defer rootcommon.CleanupBodyStorage(context)

	info := &RelayInfo{TaskRelayInfo: &TaskRelayInfo{}, ChannelMeta: &ChannelMeta{UpstreamModelName: constant.MiniMaxH3ModelName}}
	require.Nil(t, ValidateVolcengineVideoRequest(context, info))
	storedReq, err := GetTaskRequest(context)
	require.NoError(t, err)
	require.NotNil(t, storedReq.Sampling)
	require.NotNil(t, storedReq.Sampling.NumInferenceSteps)
	assert.Equal(t, 6, *storedReq.Sampling.NumInferenceSteps)
	require.NotNil(t, storedReq.Sampling.MomoFace)
	assert.True(t, *storedReq.Sampling.MomoFace)
}

func TestValidateVolcengineVideoRequestAcceptsGoldfishLoraFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	request := httptest.NewRequest(http.MethodPost, "/v1/videos", strings.NewReader(`{
		"model":"h3-goldfish",
		"content":[{"type":"text","text":"a realistic portrait"}],
		"duration":5,
		"ratio":"16:9",
		"lora_preset":"momo_face",
		"lora_strength":0.8
	}`))
	request.Header.Set("Content-Type", "application/json")
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = request
	defer rootcommon.CleanupBodyStorage(context)

	info := &RelayInfo{TaskRelayInfo: &TaskRelayInfo{}, ChannelMeta: &ChannelMeta{UpstreamModelName: constant.MiniMaxH3GoldfishModelName}}
	taskErr := ValidateVolcengineVideoRequest(context, info)

	require.Nil(t, taskErr)
}

func TestValidateVolcengineVideoRequestRejectsUnsupportedH3SamplingField(t *testing.T) {
	gin.SetMode(gin.TestMode)
	request := httptest.NewRequest(http.MethodPost, "/v1/videos", strings.NewReader(`{
		"model":"MiniMax-H3",
		"content":[{"type":"text","text":"animate"}],
		"duration":5,
		"ratio":"16:9",
		"sampling":{"flow_shift":12}
	}`))
	request.Header.Set("Content-Type", "application/json")
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = request
	defer rootcommon.CleanupBodyStorage(context)

	info := &RelayInfo{TaskRelayInfo: &TaskRelayInfo{}, ChannelMeta: &ChannelMeta{UpstreamModelName: constant.MiniMaxH3ModelName}}
	taskErr := ValidateVolcengineVideoRequest(context, info)
	require.NotNil(t, taskErr)
	assert.Equal(t, "unsupported_parameter", taskErr.Code)
}

func TestValidateVolcengineVideoRequestRejectsNonCanonicalFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	request := httptest.NewRequest(http.MethodPost, "/v1/videos", strings.NewReader(`{
		"model":"seedance-2.0-720p",
		"content":[{"type":"text","text":"animate"}],
		"duration":5,
		"ratio":"16:9",
		"resolution":"720p",
		"reference_images":["https://example.com/person.png"]
	}`))
	request.Header.Set("Content-Type", "application/json")
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = request
	defer rootcommon.CleanupBodyStorage(context)

	taskErr := ValidateVolcengineVideoRequest(context, &RelayInfo{TaskRelayInfo: &TaskRelayInfo{}})

	require.NotNil(t, taskErr)
	assert.Equal(t, "unsupported_parameter", taskErr.Code)
}

func TestValidateVolcengineVideoRequestRejectsInvalidDurationAndContent(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{
			name: "zero duration",
			body: `{"model":"seedance-2.0-720p","content":[{"type":"text","text":"animate"}],"duration":0,"ratio":"16:9","resolution":"720p"}`,
		},
		{
			name: "fractional duration",
			body: `{"model":"seedance-2.0-720p","content":[{"type":"text","text":"animate"}],"duration":5.5,"ratio":"16:9","resolution":"720p"}`,
		},
		{
			name: "field does not match content type",
			body: `{"model":"seedance-2.0-720p","content":[{"type":"text","text":"animate","image_url":{"url":"https://example.com/ignored.png"}}],"duration":5,"ratio":"16:9","resolution":"720p"}`,
		},
		{
			name: "empty media url",
			body: `{"model":"seedance-2.0-720p","content":[{"type":"text","text":"animate"},{"type":"image_url","image_url":{"url":""}}],"duration":5,"ratio":"16:9","resolution":"720p"}`,
		},
		{
			name: "text role",
			body: `{"model":"seedance-2.0-720p","content":[{"type":"text","text":"animate","role":"reference_image"}],"duration":5,"ratio":"16:9","resolution":"720p"}`,
		},
		{
			name: "role does not match media type",
			body: `{"model":"seedance-2.0-720p","content":[{"type":"text","text":"animate"},{"type":"image_url","role":"reference_video","image_url":{"url":"https://example.com/reference.png"}}],"duration":5,"ratio":"16:9","resolution":"720p"}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/v1/videos", strings.NewReader(test.body))
			request.Header.Set("Content-Type", "application/json")
			context, _ := gin.CreateTestContext(httptest.NewRecorder())
			context.Request = request
			defer rootcommon.CleanupBodyStorage(context)

			taskErr := ValidateVolcengineVideoRequest(context, &RelayInfo{TaskRelayInfo: &TaskRelayInfo{}})

			require.NotNil(t, taskErr)
			assert.Contains(t, []string{"invalid_duration", "invalid_request", "invalid_content"}, taskErr.Code)
		})
	}
}

func TestValidateVolcengineVideoRequestRejectsClientAssetReferences(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/v1/videos", strings.NewReader(`{
		"model":"seedance-2.0-mini",
		"content":[{"type":"text","text":"animate"},{"type":"image_url","image_url":{"url":"asset://asset-private"}}],
		"duration":5,"ratio":"16:9","resolution":"720p"
	}`))
	request.Header.Set("Content-Type", "application/json")
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = request
	defer rootcommon.CleanupBodyStorage(context)

	taskErr := ValidateVolcengineVideoRequest(context, &RelayInfo{TaskRelayInfo: &TaskRelayInfo{}})
	require.NotNil(t, taskErr)
	assert.Equal(t, "invalid_content", taskErr.Code)
}

// TestTaskDurationBounds guards the billing invariant that user-supplied
// video duration (a quota multiplier via OtherRatio "seconds") is bounded, so
// it can never overflow quota calculation into a negative charge.
func TestTaskDurationBounds(t *testing.T) {
	gin.SetMode(gin.TestMode)

	newContext := func(t *testing.T, body string) (*gin.Context, *RelayInfo) {
		request := httptest.NewRequest(http.MethodPost, "/v1/video/generations", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		context, _ := gin.CreateTestContext(httptest.NewRecorder())
		context.Request = request
		return context, &RelayInfo{TaskRelayInfo: &TaskRelayInfo{}}
	}

	tests := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{
			name:    "huge duration is rejected",
			body:    `{"model":"sora-2","prompt":"a cat","duration":9999999999}`,
			wantErr: true,
		},
		{
			name:    "huge seconds string is rejected",
			body:    `{"model":"sora-2","prompt":"a cat","seconds":"9999999999"}`,
			wantErr: true,
		},
		{
			name:    "negative duration is rejected",
			body:    `{"model":"sora-2","prompt":"a cat","duration":-8}`,
			wantErr: true,
		},
		{
			name:    "non integer duration string is rejected",
			body:    `{"model":"sora-2","prompt":"a cat","duration":"abc"}`,
			wantErr: true,
		},
		{
			name:    "floating duration is rejected",
			body:    `{"model":"sora-2","prompt":"a cat","duration":5.5}`,
			wantErr: true,
		},
		{
			name:    "boolean duration is rejected",
			body:    `{"model":"sora-2","prompt":"a cat","duration":true}`,
			wantErr: true,
		},
		{
			name:    "null duration is rejected",
			body:    `{"model":"sora-2","prompt":"a cat","duration":null}`,
			wantErr: true,
		},
		{
			name:    "non integer seconds string is rejected",
			body:    `{"model":"sora-2","prompt":"a cat","seconds":"abc"}`,
			wantErr: true,
		},
		{
			name:    "numeric seconds is rejected",
			body:    `{"model":"sora-2","prompt":"a cat","seconds":5}`,
			wantErr: true,
		},
		{
			name:    "null seconds is rejected",
			body:    `{"model":"sora-2","prompt":"a cat","seconds":null}`,
			wantErr: true,
		},
		{
			name:    "invalid seconds is rejected when duration is also present",
			body:    `{"model":"sora-2","prompt":"a cat","duration":5,"seconds":"abc"}`,
			wantErr: true,
		},
		{
			name: "normal duration is accepted",
			body: `{"model":"sora-2","prompt":"a cat","seconds":"8"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name+" (multipart direct)", func(t *testing.T) {
			context, info := newContext(t, tt.body)
			taskErr := ValidateMultipartDirect(context, info)
			if tt.wantErr {
				require.NotNil(t, taskErr)
				require.Equal(t, http.StatusBadRequest, taskErr.StatusCode)
			} else {
				require.Nil(t, taskErr)
			}
		})
		t.Run(tt.name+" (basic task request)", func(t *testing.T) {
			context, info := newContext(t, tt.body)
			taskErr := ValidateBasicTaskRequest(context, info, constant.TaskActionGenerate)
			if tt.wantErr {
				require.NotNil(t, taskErr)
				require.Equal(t, http.StatusBadRequest, taskErr.StatusCode)
			} else {
				require.Nil(t, taskErr)
			}
		})
	}
}
