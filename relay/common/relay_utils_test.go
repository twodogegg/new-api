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

func TestValidateMultipartDirectAcceptsUnifiedVideoReferences(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := strings.NewReader(`{
		"model":"seedance-2.0-720p",
		"prompt":"animate",
		"duration":5,
		"reference_images":["https://example.com/person.png"],
		"reference_videos":["https://example.com/action.mp4"],
		"generate_audio":false
	}`)
	request := httptest.NewRequest(http.MethodPost, "/v1/videos", body)
	request.Header.Set("Content-Type", "application/json")
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = request
	defer rootcommon.CleanupBodyStorage(context)
	info := &RelayInfo{TaskRelayInfo: &TaskRelayInfo{}}

	taskErr := ValidateMultipartDirect(context, info)

	require.Nil(t, taskErr)
	storedReq, err := GetTaskRequest(context)
	require.NoError(t, err)
	require.NotNil(t, storedReq.GenerateAudio)
	assert.False(t, *storedReq.GenerateAudio)
	assert.Equal(t, []string{"https://example.com/person.png"}, storedReq.ReferenceImages)
	assert.Equal(t, []string{"https://example.com/action.mp4"}, storedReq.ReferenceVideos)
	assert.Equal(t, constant.TaskActionGenerate, info.Action)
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
