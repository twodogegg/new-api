package controller

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type imageLogFetchTransport func(*http.Request) (*http.Response, error)

func (transport imageLogFetchTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestImageLogCOSImagesResolveOnRead(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.ImageLog{}))
	previousDB := model.DB
	model.DB = db
	setting := config.GlobalConfig.Get("cos_storage").(*system_setting.COSStorageSetting)
	previousCOS := *setting
	*setting = system_setting.COSStorageSetting{Enabled: true, Bucket: "image-test-123", Region: "ap-guangzhou", SecretID: "test-id", SecretKey: "test-key", RetentionDays: 14, URLExpireSeconds: 300}
	fetchSetting := system_setting.GetFetchSetting()
	previousFetch := *fetchSetting
	fetchSetting.EnableSSRFProtection = false
	service.InitHttpClient()
	t.Cleanup(func() {
		model.DB = previousDB
		*setting, *fetchSetting = previousCOS, previousFetch
		service.InitHttpClient()
	})
	const objectKey = "new-api-uploads/platform/2026/10/image_test.png"
	log := &model.ImageLog{UserId: 7, Images: `["` + service.COSObjectKeyReferencePrefix + objectKey + `"]`, ImageCount: 1}
	require.NoError(t, model.RecordImageLog(log))
	var signedQueries []string
	service.GetHttpClient().Transport = imageLogFetchTransport(func(request *http.Request) (*http.Response, error) {
		assert.Equal(t, "image-test-123.cos.ap-guangzhou.myqcloud.com", request.URL.Hostname())
		assert.Equal(t, "/"+objectKey, request.URL.Path)
		assert.NotEmpty(t, request.URL.Query().Get("q-signature"))
		signedQueries = append(signedQueries, request.URL.RawQuery)
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"image/png"}}, Body: io.NopCloser(strings.NewReader("image bytes")), Request: request}, nil
	})
	for _, viewer := range []int{7, 8, 7} {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/image-logs/"+strconv.Itoa(log.ID)+"/images/output/0", nil)
		c.Params = gin.Params{{Key: "id", Value: strconv.Itoa(log.ID)}, {Key: "kind", Value: "output"}, {Key: "index", Value: "0"}}
		c.Set("id", viewer)
		c.Set("role", common.RoleCommonUser)
		GetImageLogImage(c)
		if viewer == 8 {
			assert.Equal(t, http.StatusNotFound, recorder.Code)
			assert.Len(t, signedQueries, 1, "another user's image must not be fetched")
			continue
		}
		assert.Equal(t, http.StatusOK, recorder.Code)
		assert.Equal(t, "image/png", recorder.Header().Get("Content-Type"))
		assert.Equal(t, "image bytes", recorder.Body.String())
		setting.URLExpireSeconds = 600
	}
	require.Len(t, signedQueries, 2)
	assert.NotEqual(t, signedQueries[0], signedQueries[1], "the saved object key is signed on each view")
}

func TestImageLogPayloadDisplayRedaction(t *testing.T) {
	longBase64 := strings.Repeat("aGVsbG8=", 200) // 1600 chars of valid base64
	longDataUrl := "data:image/png;base64," + longBase64

	tests := []struct {
		name        string
		payload     string
		wantOmitted bool
		wantUntouch []string // substrings that must survive verbatim
	}{
		{
			name:        "empty payload",
			payload:     "",
			wantOmitted: false,
			wantUntouch: []string{""},
		},
		{
			name:        "invalid json returned as is",
			payload:     "upstream exploded",
			wantOmitted: false,
			wantUntouch: []string{"upstream exploded"},
		},
		{
			name:        "data url in request body is replaced",
			payload:     `{"model":"gpt-image-1","image":"` + longDataUrl + `","n":2}`,
			wantOmitted: true,
			wantUntouch: []string{`"model":"gpt-image-1"`, `"n":2`},
		},
		{
			name:        "raw b64_json in response body is replaced",
			payload:     `{"data":[{"b64_json":"` + longBase64 + `"}],"created":1756000000}`,
			wantOmitted: true,
			wantUntouch: []string{`"created":1756000000`},
		},
		{
			name:        "short base64-like strings survive",
			payload:     `{"size":"1024x1024","quality":"aGVsbG8="}`,
			wantOmitted: false,
			wantUntouch: []string{`"quality":"aGVsbG8="`},
		},
		{
			name:        "image urls survive",
			payload:     `{"data":[{"url":"https://cdn.example.com/img/` + strings.Repeat("ab", 600) + `.png"}]}`,
			wantOmitted: false,
			wantUntouch: []string{"https://cdn.example.com/img/"},
		},
		{
			name:        "nested array entries are replaced",
			payload:     `{"input_image":["` + longDataUrl + `","` + longDataUrl + `"]}`,
			wantOmitted: true,
			wantUntouch: []string{`"input_image"`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := common.RedactBase64ImagePayloads(tt.payload)
			if tt.wantOmitted {
				require.Contains(t, got, "base64 image data omitted")
				require.NotContains(t, got, longBase64)
				require.NotContains(t, got, "data:image/png;base64,")
			}
			for _, want := range tt.wantUntouch {
				assert.Contains(t, got, want)
			}
		})
	}
}

func TestParseImageDataUrl(t *testing.T) {
	mediaType, payload, ok := parseImageDataUrl("data:image/png;base64,aGVsbG8=")
	require.True(t, ok)
	assert.Equal(t, "image/png", mediaType)
	assert.Equal(t, "aGVsbG8=", payload)

	_, _, ok = parseImageDataUrl("https://cdn.example.com/a.png")
	assert.False(t, ok)

	_, _, ok = parseImageDataUrl("data:image/png;base64,")
	assert.False(t, ok)
}

func TestIsBase64ImagePayload(t *testing.T) {
	assert.True(t, common.IsBase64ImagePayload(strings.Repeat("QUJD", 300)))
	assert.True(t, common.IsBase64ImagePayload("data:image/jpeg;base64,"+strings.Repeat("QUJD", 300)))
	assert.False(t, common.IsBase64ImagePayload(strings.Repeat("QUJD", 10)))          // too short
	assert.False(t, common.IsBase64ImagePayload(strings.Repeat("hello world ", 200))) // not base64 charset
}
