package relay

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"hash/crc64"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/system_setting"
	hosttypes "github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

type imageLogRoundTripper func(*http.Request) (*http.Response, error)

func (transport imageLogRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestImageRelayLogsDatabase(t *testing.T) {
	var driver gorm.Dialector
	switch os.Getenv("TEST_IMAGE_LOG_DB_DIALECT") {
	case "", "sqlite":
		driver = sqlite.Open(":memory:")
	case "mysql":
		require.NotEmpty(t, os.Getenv("TEST_MYSQL_DSN"))
		driver = mysql.Open(os.Getenv("TEST_MYSQL_DSN"))
	case "postgres":
		require.NotEmpty(t, os.Getenv("TEST_POSTGRES_DSN"))
		driver = postgres.New(postgres.Config{DSN: os.Getenv("TEST_POSTGRES_DSN"), PreferSimpleProtocol: true})
	default:
		t.Fatal("unsupported image log test database")
	}
	db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: fmt.Sprintf("image_test_%d_", time.Now().UnixNano())}})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	models := []any{&model.ImageLog{}, &model.User{}, &model.Channel{}}
	require.NoError(t, db.AutoMigrate(models...))
	require.NoError(t, db.AutoMigrate(&model.ImageLog{}))
	t.Cleanup(func() { require.NoError(t, db.Migrator().DropTable(models...)) })
	var version string
	versionQuery := "SELECT version()"
	if db.Dialector.Name() == "sqlite" {
		versionQuery = "SELECT sqlite_version()"
	}
	require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
	t.Logf("database: %s %s", db.Dialector.Name(), version)

	previousDB := model.DB
	previousConsume, previousBatch := common.LogConsumeEnabled, common.BatchUpdateEnabled
	previousStreamTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	model.DB = db
	common.LogConsumeEnabled, common.BatchUpdateEnabled = false, false
	setting := config.GlobalConfig.Get("cos_storage").(*system_setting.COSStorageSetting)
	previousCOS := *setting
	*setting = system_setting.COSStorageSetting{Bucket: "image-test-123", Region: "ap-guangzhou", SecretID: "test-id", SecretKey: "test-key", RetentionDays: 14, URLExpireSeconds: 300}
	fetchSetting := system_setting.GetFetchSetting()
	previousFetch := *fetchSetting
	fetchSetting.EnableSSRFProtection = false
	previousTransport := http.DefaultTransport
	t.Cleanup(func() {
		model.DB = previousDB
		common.LogConsumeEnabled, common.BatchUpdateEnabled = previousConsume, previousBatch
		constant.StreamingTimeout = previousStreamTimeout
		*setting, *fetchSetting = previousCOS, previousFetch
		http.DefaultTransport = previousTransport
		service.InitHttpClient()
	})
	service.InitHttpClient()
	user := &model.User{Username: "image-owner"}
	channel := &model.Channel{Name: "image-channel"}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(channel).Error)
	var imageBuffer bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.NoCompression}
	require.NoError(t, encoder.Encode(&imageBuffer, image.NewNRGBA(image.Rect(0, 0, 256, 256))))
	png := imageBuffer.Bytes()
	pngBase64 := base64.StdEncoding.EncodeToString(png)

	for _, tc := range []struct {
		name                      string
		cos, remote, stream, edit bool
		disabled, upstreamFailure bool
		uploadFailure             bool
		largeReference            bool
		object, split             bool
	}{
		{name: "base64 is archived to COS", cos: true},
		{name: "URL is archived to COS", cos: true, remote: true},
		{name: "object shaped data is archived", cos: true, object: true},
		{name: "split URL and base64 archive one image", cos: true, split: true},
		{name: "completed stream is archived", cos: true, stream: true},
		{name: "multipart edit includes references", cos: true, edit: true},
		{name: "reference larger than 20 MiB is archived", cos: true, edit: true, largeReference: true},
		{name: "COS failure preserves metadata without blobs", cos: true, uploadFailure: true},
		{name: "COS disabled preserves metadata without blobs"},
		{name: "image logging disabled", cos: true, disabled: true},
		{name: "upstream failure is not a success log", cos: true, upstreamFailure: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, db.Where("1 = 1").Delete(&model.ImageLog{}).Error)
			t.Setenv("IMAGE_LOG_ENABLED", fmt.Sprint(!tc.disabled))
			setting.Enabled = tc.cos
			referencePNG := png
			if tc.largeReference {
				var referenceBuffer bytes.Buffer
				require.NoError(t, encoder.Encode(&referenceBuffer, image.NewNRGBA(image.Rect(0, 0, 2300, 2300))))
				referencePNG = referenceBuffer.Bytes()
				require.Greater(t, len(referencePNG), 20<<20)
			}
			uploads := 0
			var uploadedKeys []string
			recorder := httptest.NewRecorder()
			http.DefaultTransport = imageLogRoundTripper(func(request *http.Request) (*http.Response, error) {
				require.Equal(t, "image-test-123.cos.ap-guangzhou.myqcloud.com", request.URL.Hostname())
				var pending model.ImageLog
				require.NoError(t, db.First(&pending).Error)
				assert.Equal(t, "[]", pending.Images, "only object paths will be published after archival")
				assert.Equal(t, "[]", pending.ReferenceImages)
				assert.False(t, strings.Contains(pending.ResponseBody, pngBase64))
				assert.True(t, recorder.Flushed, "generation is delivered before COS archival")
				assert.Equal(t, http.MethodPut, request.Method)
				assert.Equal(t, "image/png", request.Header.Get("Content-Type"))
				body, readErr := io.ReadAll(request.Body)
				require.NoError(t, readErr)
				if uploads == 0 {
					assert.Equal(t, png, body)
				} else {
					assert.True(t, bytes.Equal(referencePNG, body), "COS receives the complete reference image")
				}
				uploads++
				uploadedKeys = append(uploadedKeys, strings.TrimPrefix(request.URL.Path, "/"))
				status := http.StatusOK
				if tc.uploadFailure {
					status = http.StatusForbidden
				}
				header := make(http.Header)
				header.Set("x-cos-hash-crc64ecma", strconv.FormatUint(crc64.Checksum(body, crc64.MakeTable(crc64.ECMA)), 10))
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("")), Header: header, Request: request}, nil
			})
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				if request.Method == http.MethodGet {
					w.Header().Set("Content-Type", "image/png")
					_, _ = w.Write(png)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				if tc.upstreamFailure {
					w.WriteHeader(http.StatusBadGateway)
					_, _ = io.WriteString(w, `{"error":{"message":"upstream failed","type":"upstream_error"}}`)
					return
				}
				if tc.stream {
					w.Header().Set("Content-Type", "text/event-stream")
					_, _ = fmt.Fprintf(w, "data: {\"type\":\"image_generation.partial_image\",\"b64_json\":\"preview\"}\n\ndata: {\"type\":\"image_generation.completed\",\"b64_json\":\"%s\"}\n\ndata: [DONE]\n\n", pngBase64)
				} else if tc.remote {
					_, _ = fmt.Fprintf(w, `{"data":[{"url":"http://%s/image.png"}]}`, request.Host)
				} else if tc.object {
					_, _ = fmt.Fprintf(w, `{"data":{"b64_json":"%s"}}`, pngBase64)
				} else if tc.split {
					_, _ = fmt.Fprintf(w, `{"data":[{"url":"http://%s/image.png"},{"b64_json":"%s"},{"revised_prompt":"a cat"}]}`, request.Host, pngBase64)
				} else {
					_, _ = fmt.Fprintf(w, `{"data":[{"b64_json":"%s"}]}`, pngBase64)
				}
			}))
			defer upstream.Close()
			c, _ := gin.CreateTestContext(recorder)
			defer common.CleanupBodyStorage(c)
			path := "/v1/images/generations"
			mode := relayconstant.RelayModeImagesGenerations
			body := bytes.NewBufferString(fmt.Sprintf(`{"model":"gpt-image-2","prompt":"a cat","stream":%t}`, tc.stream))
			contentType := "application/json"
			if tc.edit {
				path, mode = "/v1/images/edits", relayconstant.RelayModeImagesEdits
				body.Reset()
				writer := multipart.NewWriter(body)
				require.NoError(t, writer.WriteField("model", "gpt-image-2"))
				require.NoError(t, writer.WriteField("prompt", "a cat"))
				file, err := writer.CreateFormFile("image", "reference.png")
				require.NoError(t, err)
				_, err = file.Write(referencePNG)
				require.NoError(t, err)
				require.NoError(t, writer.Close())
				contentType = writer.FormDataContentType()
			}
			c.Request = httptest.NewRequest(http.MethodPost, path, body)
			c.Request.Header.Set("Content-Type", contentType)
			common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeOpenAI)
			common.SetContextKey(c, constant.ContextKeyChannelId, channel.Id)
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, upstream.URL)
			common.SetContextKey(c, common.RequestIdKey, "image-request")
			request, err := helper.GetAndValidOpenAIImageRequest(c, mode)
			require.NoError(t, err)
			info := &relaycommon.RelayInfo{Request: request, OriginModelName: "gpt-image-2", UserId: user.Id, TokenId: 8,
				StartTime: time.Now(), RelayMode: mode, RequestURLPath: path, IsStream: tc.stream,
				PriceData: hosttypes.PriceData{UsePrice: true, FreeModel: true, GroupRatioInfo: hosttypes.GroupRatioInfo{GroupRatio: 1}},
			}
			apiErr := ImageHelper(c, info)
			if tc.upstreamFailure {
				require.NotNil(t, apiErr)
				assert.Equal(t, http.StatusBadGateway, apiErr.StatusCode)
			} else {
				require.Nil(t, apiErr)
				assert.Contains(t, recorder.Body.String(), "data")
			}
			var logs []model.ImageLog
			require.NoError(t, db.Find(&logs).Error)
			if tc.disabled || tc.upstreamFailure {
				assert.Empty(t, logs)
				assert.Zero(t, uploads)
				return
			}
			require.Len(t, logs, 1)
			log := logs[0]
			assert.Equal(t, "gpt-image-2", log.ModelName)
			assert.Equal(t, "a cat", log.Prompt)
			assert.Equal(t, "image-request", log.RequestId)
			assert.Equal(t, user.Id, log.UserId)
			assert.Equal(t, channel.Id, log.ChannelId)
			assert.Equal(t, "success", log.Status)
			assert.Empty(t, log.ErrorMessage)
			assert.False(t, strings.Contains(log.RequestBody+log.ResponseBody+log.Images+log.ReferenceImages, pngBase64))
			if tc.edit {
				assert.Equal(t, "edit", log.Operation)
			} else {
				assert.Equal(t, "generation", log.Operation)
			}
			source, found, err := model.GetImageLogImage(&user.Id, log.ID, "output", 0)
			require.NoError(t, err)
			if tc.cos {
				wantUploads := 1
				if tc.edit {
					wantUploads++
				}
				assert.Equal(t, wantUploads, uploads)
				if !tc.uploadFailure {
					require.True(t, found)
					assert.Equal(t, 1, log.ImageCount)
					assert.Equal(t, service.COSObjectKeyReferencePrefix+uploadedKeys[0], source)
					assert.Regexp(t, `^new-api-uploads/platform/\d{4}/\d{2}/image_.+\.png$`, uploadedKeys[0])
					if tc.edit {
						assert.Equal(t, 1, log.ReferenceImageCount)
						source, found, err = model.GetImageLogImage(&user.Id, log.ID, "reference", 0)
						require.NoError(t, err)
						require.True(t, found)
						assert.Equal(t, service.COSObjectKeyReferencePrefix+uploadedKeys[1], source)
						assert.Regexp(t, `^new-api-uploads/platform/\d{4}/\d{2}/image_.+\.png$`, uploadedKeys[1])
					}
					return
				}
			} else {
				assert.Zero(t, uploads)
			}
			assert.False(t, found)
			assert.Zero(t, log.ImageCount)
			assert.Zero(t, log.ReferenceImageCount)
			assert.Equal(t, "[]", log.Images)
			assert.Equal(t, "[]", log.ReferenceImages)
		})
	}

}
