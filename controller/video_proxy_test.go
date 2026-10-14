package controller

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"hash/crc64"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relay"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVideoProxyDownloadsH3ContentWithStoredKey(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Task{}))

	originalMemoryCacheEnabled := common.MemoryCacheEnabled
	common.MemoryCacheEnabled = false
	t.Cleanup(func() { common.MemoryCacheEnabled = originalMemoryCacheEnabled })

	fetchSetting := system_setting.GetFetchSetting()
	originalFetchSetting := *fetchSetting
	fetchSetting.EnableSSRFProtection = true
	fetchSetting.AllowPrivateIp = false
	fetchSetting.AllowedPorts = []string{"80", "443"}
	t.Cleanup(func() { *fetchSetting = originalFetchSetting })
	service.InitHttpClient()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/v1/videos/upstream-task/content", r.URL.Path)
		require.Equal(t, "Bearer stored-task-key", r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "video/mp4")
		_, _ = w.Write([]byte("h3-video"))
	}))
	defer upstream.Close()

	channel := &model.Channel{
		Type:    constant.ChannelTypeMiniMax,
		Key:     "channel-key",
		BaseURL: common.GetPointer(upstream.URL),
		Models:  "MiniMax-H3",
		Group:   "default",
	}
	require.NoError(t, db.Create(channel).Error)

	task := &model.Task{
		TaskID:    "public-task",
		UserId:    1,
		ChannelId: channel.Id,
		Platform:  constant.TaskPlatformMiniMaxV2,
		Status:    model.TaskStatusSuccess,
		PrivateData: model.TaskPrivateData{
			UpstreamTaskID: "upstream-task",
			Key:            "stored-task-key",
		},
	}
	require.NoError(t, task.Insert())

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/videos/public-task/content", nil)
	ctx.Params = gin.Params{{Key: "task_id", Value: "public-task"}}
	ctx.Set("id", 1)

	VideoProxy(ctx)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, "video/mp4", recorder.Header().Get("Content-Type"))
	require.Equal(t, "h3-video", recorder.Body.String())
}

type cosVideoPollingAdaptor struct {
	result     relaycommon.TaskInfo
	data       string
	download   string
	multiVideo bool
}

func (*cosVideoPollingAdaptor) Init(*relaycommon.RelayInfo) {}
func (a *cosVideoPollingAdaptor) FetchTask(string, string, *model.Task, string) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(a.data))}, nil
}
func (a *cosVideoPollingAdaptor) ParseTaskResult(*model.Task, *http.Response, []byte) (*relaycommon.TaskInfo, error) {
	return &a.result, nil
}
func (*cosVideoPollingAdaptor) AdjustBillingOnComplete(*model.Task, *relaycommon.TaskInfo) int {
	return 0
}
func (a *cosVideoPollingAdaptor) ListArtifacts(*model.Task) ([]types.TaskArtifact, error) {
	if !a.multiVideo {
		return nil, nil
	}
	return []types.TaskArtifact{{Key: "video_0", Type: "video"}, {Key: "video_1", Type: "video"}}, nil
}
func (a *cosVideoPollingAdaptor) BuildContentRequest(_ context.Context, _ *model.Task, key string, _ types.TaskArtifactClientRequest) (*types.TaskContentRequest, error) {
	if !a.multiVideo {
		return nil, nil
	}
	return &types.TaskContentRequest{URL: a.download + "/" + key, Method: http.MethodGet, Headers: map[string]string{"X-Goog-Api-Key": "provider-key"}}, nil
}

func TestTaskCOSMediaDatabase(t *testing.T) {
	db, dialect := openTaskDialectDatabase(t, &model.Task{}, &model.Channel{})
	previousDB := model.DB
	previousDatabaseType := common.MainDatabaseType()
	previousCache := common.MemoryCacheEnabled
	previousFactory := service.GetTaskAdaptorFunc
	model.DB = db
	common.SetMainDatabaseType(dialect)
	common.MemoryCacheEnabled = false
	setting := config.GlobalConfig.Get("cos_storage").(*system_setting.COSStorageSetting)
	previousCOS := *setting
	*setting = system_setting.COSStorageSetting{Enabled: true, Bucket: "video-test-123", Region: "ap-guangzhou", SecretID: "test-id", SecretKey: "test-key", RetentionDays: 14, URLExpireSeconds: 300}
	fetchSetting := system_setting.GetFetchSetting()
	previousFetch := *fetchSetting
	fetchSetting.EnableSSRFProtection = false
	previousTransport := http.DefaultTransport
	service.InitHttpClient()
	t.Cleanup(func() {
		model.DB = previousDB
		common.SetMainDatabaseType(previousDatabaseType)
		common.MemoryCacheEnabled = previousCache
		service.GetTaskAdaptorFunc = previousFactory
		*setting, *fetchSetting = previousCOS, previousFetch
		http.DefaultTransport = previousTransport
		service.InitHttpClient()
	})
	video := []byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isomvideo-content")
	videoBase64 := base64.StdEncoding.EncodeToString(video)
	image, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aC9sAAAAASUVORK5CYII=")
	require.NoError(t, err)
	audio := []byte("RIFF\x10\x00\x00\x00WAVEfmt \x10\x00\x00\x00")
	for _, tc := range []struct {
		name          string
		channelType   int
		inline, multi bool
		redirect      bool
		nativeInputs  bool
		h3Inputs      bool
		action        string
		uploadFailure bool
		disabled      bool
	}{
		{name: "H3 content uses the stored key", channelType: constant.ChannelTypeMiniMax},
		{name: "plugin archives every video", channelType: constant.ChannelTypeTaskPlugin, multi: true},
		{name: "H3 plugin generation and singular media fields are archived", channelType: constant.ChannelTypeTaskPlugin, multi: true, h3Inputs: true, action: "video_generation"},
		{name: "redirect does not forward provider credentials", channelType: constant.ChannelTypeTaskPlugin, multi: true, redirect: true},
		{name: "Vertex inline video is archived", channelType: constant.ChannelTypeVertexAi, inline: true},
		{name: "native plugin media and video extension are archived", channelType: constant.ChannelTypeVertexAi, inline: true, nativeInputs: true, action: "video_extension"},
		{name: "COS failure keeps task successful", channelType: constant.ChannelTypeVertexAi, inline: true, uploadFailure: true},
		{name: "disabled COS does not archive", channelType: constant.ChannelTypeVertexAi, inline: true, disabled: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setting.Enabled = !tc.disabled
			require.NoError(t, db.Where("1 = 1").Delete(&model.Task{}).Error)
			require.NoError(t, db.Where("1 = 1").Delete(&model.Channel{}).Error)
			objects := make(map[string][]byte)
			uploads, reads, downloads := 0, 0, 0
			http.DefaultTransport = imageLogFetchTransport(func(req *http.Request) (*http.Response, error) {
				require.Equal(t, "video-test-123.cos.ap-guangzhou.myqcloud.com", req.URL.Hostname())
				require.Equal(t, http.MethodPut, req.Method)
				content, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				key := strings.TrimPrefix(req.URL.Path, "/")
				assert.Regexp(t, `^new-api-uploads/platform/\d{4}/\d{2}/(image|video|audio)_.+\.(png|mp4|wav)$`, key)
				assert.Empty(t, req.Header.Get("X-Goog-Api-Key"))
				if req.Header.Get("Content-Type") == "video/mp4" {
					assert.Equal(t, video, content)
				}
				if uploads >= 3 {
					var latest model.Task
					require.NoError(t, db.Where("task_id = ?", "public-video").First(&latest).Error)
					latest.PrivateData.PluginState = []byte(`{"latest":true}`)
					latest.PrivateData.ResultURL = "https://provider.example/renewed"
					require.NoError(t, db.Model(&latest).Update("private_data", latest.PrivateData).Error)
				}
				uploads++
				objects[key] = content
				status := http.StatusOK
				if tc.uploadFailure {
					status = http.StatusForbidden
				}
				header := make(http.Header)
				header.Set("x-cos-hash-crc64ecma", strconv.FormatUint(crc64.Checksum(content, crc64.MakeTable(crc64.ECMA)), 10))
				return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader("")), Request: req}, nil
			})
			redirectReads := 0
			media := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				redirectReads++
				assert.Empty(t, req.Header.Get("X-Goog-Api-Key"))
				assert.Empty(t, req.Header.Get("Authorization"))
				w.Header().Set("Content-Type", "video/mp4")
				_, _ = w.Write(video)
			}))
			defer media.Close()
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				downloads++
				if tc.multi {
					assert.Equal(t, "provider-key", req.Header.Get("X-Goog-Api-Key"))
				} else {
					assert.Equal(t, "/v1/videos/provider-task/content", req.URL.Path)
					assert.Equal(t, "Bearer stored-task-key", req.Header.Get("Authorization"))
				}
				if tc.redirect {
					http.Redirect(w, req, media.URL+"/video.mp4", http.StatusFound)
					return
				}
				w.Header().Set("Content-Type", "video/mp4")
				_, _ = w.Write(video)
			}))
			defer upstream.Close()
			baseURL := upstream.URL
			ch := &model.Channel{Type: tc.channelType, Key: "channel-key", BaseURL: &baseURL}
			require.NoError(t, db.Create(ch).Error)
			request := relaycommon.TaskSubmitReq{Model: "video-model", Prompt: "a cat", Duration: 8,
				ReferenceImages: []string{"data:image/png;base64," + base64.StdEncoding.EncodeToString(image)},
				ReferenceVideos: []string{"data:video/mp4;base64," + videoBase64},
				ReferenceAudios: []string{"data:audio/wav;base64," + base64.StdEncoding.EncodeToString(audio)},
			}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", nil)
			c.Set("task_request", request)
			info := &relaycommon.RelayInfo{OriginModelName: "video-model", UserId: 7, TaskRelayInfo: &relaycommon.TaskRelayInfo{Action: constant.TaskActionReferenceToVideo}}
			if tc.nativeInputs {
				c.Set("task_request", map[string]any{"model": request.Model, "prompt": request.Prompt, "duration": request.Duration,
					"metadata": map[string]any{"content": request.VideoContent()},
				})
			}
			if tc.h3Inputs {
				c.Set("task_request", map[string]any{"model": request.Model, "prompt": request.Prompt, "seconds": 8,
					"reference_images": request.ReferenceImages, "reference_audio": request.ReferenceAudios, "reference_video": request.ReferenceVideos[0],
				})
			}
			if tc.action != "" {
				info.Action = tc.action
			}
			service.PrepareTaskVideoReferences(c, info)
			previousReferenceUploads := uploads
			service.PrepareTaskVideoReferences(c, info)
			assert.Equal(t, previousReferenceUploads, uploads, "channel retries reuse the prepared references")
			task := &model.Task{TaskID: "public-video", UserId: 7, ChannelId: ch.Id, Platform: constant.TaskPlatformMiniMaxV2,
				Action: info.Action, Status: model.TaskStatusSubmitted,
				PrivateData: model.TaskPrivateData{Key: "stored-task-key", UpstreamTaskID: "provider-task", VideoRequest: model.NewVideoRequestSnapshot("video-model", request)},
			}
			if prepared, exists := c.Get(service.TaskVideoRequestSnapshotKey); exists {
				task.PrivateData.VideoRequest = prepared.(*model.VideoRequestSnapshot)
			}
			require.NoError(t, task.Insert())
			// References are in the initial insert, before a poller can load it.
			var stored model.Task
			require.NoError(t, db.First(&stored, task.ID).Error)
			assert.Equal(t, model.TaskStatus(model.TaskStatusSubmitted), stored.Status)
			if !tc.uploadFailure && !tc.disabled {
				require.Len(t, stored.PrivateData.VideoRequest.Content, 4)
				for _, item := range stored.PrivateData.VideoRequest.Content[1:] {
					assert.True(t, strings.HasPrefix(item.URL, service.COSObjectKeyReferencePrefix))
				}
				detail := relay.TaskModel2AdminDetailDto(&stored)
				for _, item := range detail.Request.Content[1:] {
					assert.Contains(t, item.URL, "q-signature=")
				}
			}
			adaptor := &cosVideoPollingAdaptor{result: relaycommon.TaskInfo{Status: model.TaskStatusSuccess, Progress: "100%"},
				data:       `{"response":{"videos":[{"bytesBase64Encoded":"` + videoBase64 + `","mimeType":"video/mp4"}]}}`,
				multiVideo: tc.multi, download: upstream.URL,
			}
			if tc.inline {
				adaptor.result.Url = "data:video/mp4;base64," + videoBase64
			}
			service.GetTaskAdaptorFunc = func(constant.TaskPlatform) service.TaskPollingAdaptor { return adaptor }
			require.NoError(t, service.UpdateVideoTasks(t.Context(), task.Platform,
				map[int][]string{ch.Id: {task.GetUpstreamTaskID()}}, map[string]*model.Task{task.GetUpstreamTaskID(): task}))
			require.NoError(t, db.First(&stored, task.ID).Error)
			assert.Equal(t, model.TaskStatus(model.TaskStatusSuccess), stored.Status)
			assert.Zero(t, stored.Quota)
			assert.NotContains(t, string(stored.Data), videoBase64)
			assert.NotContains(t, stored.PrivateData.ResultURL, "base64")
			if tc.disabled {
				assert.Zero(t, uploads)
				assert.Empty(t, stored.PrivateData.VideoObjects)
				return
			}
			videoCount := 1
			if tc.multi {
				videoCount = 2
			}
			assert.Equal(t, 3+videoCount, uploads)
			assert.JSONEq(t, `{"latest":true}`, string(stored.PrivateData.PluginState))
			assert.Equal(t, "https://provider.example/renewed", stored.PrivateData.ResultURL, "archival merges into the latest private state")
			if tc.uploadFailure {
				assert.Empty(t, stored.PrivateData.VideoObjects)
				return
			}
			if tc.inline {
				assert.Zero(t, downloads)
			} else {
				assert.Equal(t, videoCount, downloads)
			}
			if tc.redirect {
				assert.Equal(t, videoCount, redirectReads)
			}
			require.Len(t, stored.PrivateData.VideoObjects, videoCount)
			previousUploads := uploads
			service.ArchiveTaskVideoResult(t.Context(), adaptor, &stored, &adaptor.result)
			assert.Equal(t, previousUploads, uploads, "an archived result is not uploaded again")
			artifacts, err := projectTaskArtifacts(&stored)
			require.NoError(t, err)
			require.Len(t, artifacts, videoCount)
			// The provider can disappear after archival. COS playback does not
			// depend on that channel, and does not forward provider credentials.
			require.NoError(t, db.Delete(ch).Error)
			service.GetHttpClient().Transport = imageLogFetchTransport(func(req *http.Request) (*http.Response, error) {
				reads++
				assert.Equal(t, http.MethodGet, req.Method, "COS URLs are signed for GET, including HEAD clients")
				assert.NotEmpty(t, req.URL.Query().Get("q-signature"))
				assert.Empty(t, req.Header.Get("Authorization"))
				assert.Empty(t, req.Header.Get("X-Goog-Api-Key"))
				content, found := objects[strings.TrimPrefix(req.URL.Path, "/")]
				require.True(t, found)
				status := http.StatusOK
				header := http.Header{"Content-Type": {"video/mp4"}}
				if req.Header.Get("Range") != "" {
					status = http.StatusPartialContent
					header.Set("Content-Range", fmt.Sprintf("bytes 0-7/%d", len(content)))
					content = content[:8]
				}
				return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(bytes.NewReader(content)), Request: req}, nil
			})
			for _, viewer := range []int{8, 7} {
				recorder := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(recorder)
				c.Request = httptest.NewRequest(http.MethodGet, "/v1/videos/public-video/content", nil)
				c.Request.Header.Set("Range", "bytes=0-7")
				c.Params = gin.Params{{Key: "task_id", Value: task.TaskID}}
				c.Set("id", viewer)
				VideoProxy(c)
				if viewer == 8 {
					assert.Equal(t, http.StatusNotFound, recorder.Code)
					assert.Zero(t, reads)
				} else {
					assert.Equal(t, http.StatusPartialContent, recorder.Code, recorder.Body.String())
					assert.Equal(t, video[:8], recorder.Body.Bytes())
				}
			}
			for _, artifact := range artifacts {
				recorder := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(recorder)
				c.Request = httptest.NewRequest(http.MethodHead, "/v1/tasks/public-video/artifacts/"+artifact.Key+"/content", nil)
				c.Params = gin.Params{{Key: "key", Value: task.TaskID}, {Key: "artifact_key", Value: artifact.Key}}
				c.Set("id", 7)
				TaskArtifactContent(c)
				assert.Equal(t, http.StatusOK, recorder.Code)
				assert.Empty(t, recorder.Body.Bytes())
			}
			service.GetHttpClient().Transport = previousTransport
		})
	}
	t.Run("multipart plugin reference is read from the reusable body", func(t *testing.T) {
		setting.Enabled = true
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		file, err := writer.CreateFormFile("input_reference", "reference.png")
		require.NoError(t, err)
		_, err = file.Write(image)
		require.NoError(t, err)
		require.NoError(t, writer.Close())
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", &body)
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("_original_multipart_ct", writer.FormDataContentType())
		c.Set("task_request", map[string]any{"model": "video-model", "prompt": "a cat", "duration": "8",
			"images": []any{map[string]any{"__fileRef": jsplugin.FileReference("input_reference", 0)}},
		})
		defer common.CleanupBodyStorage(c)
		request, err := service.GetVideoRequestForArchive(c)
		require.NoError(t, err)
		assert.Equal(t, 8, request.Duration)
		var uploadedKey string
		http.DefaultTransport = imageLogFetchTransport(func(req *http.Request) (*http.Response, error) {
			content, err := io.ReadAll(req.Body)
			require.NoError(t, err)
			assert.Equal(t, image, content)
			assert.Equal(t, "image/png", req.Header.Get("Content-Type"))
			uploadedKey = strings.TrimPrefix(req.URL.Path, "/")
			header := make(http.Header)
			header.Set("x-cos-hash-crc64ecma", strconv.FormatUint(crc64.Checksum(content, crc64.MakeTable(crc64.ECMA)), 10))
			return &http.Response{StatusCode: http.StatusOK, Header: header, Body: io.NopCloser(strings.NewReader("")), Request: req}, nil
		})
		service.PrepareTaskVideoReferences(c, &relaycommon.RelayInfo{OriginModelName: "video-model", UserId: 7, TaskRelayInfo: &relaycommon.TaskRelayInfo{Action: constant.TaskActionImageToVideo}})
		prepared, exists := c.Get(service.TaskVideoRequestSnapshotKey)
		require.True(t, exists)
		task := &model.Task{TaskID: "multipart-video", UserId: 7, Action: constant.TaskActionImageToVideo, Status: model.TaskStatusSubmitted,
			PrivateData: model.TaskPrivateData{VideoRequest: prepared.(*model.VideoRequestSnapshot)},
		}
		require.NoError(t, task.Insert())
		var stored model.Task
		require.NoError(t, db.First(&stored, task.ID).Error)
		require.NotEmpty(t, uploadedKey)
		require.Len(t, stored.PrivateData.VideoRequest.Content, 2)
		assert.Equal(t, service.COSObjectKeyReferencePrefix+uploadedKey, stored.PrivateData.VideoRequest.Content[1].URL)
	})
	t.Run("H3 reference URLs are archived without an upload handle", func(t *testing.T) {
		setting.Enabled = true
		sources := map[string]struct {
			body        []byte
			contentType string
		}{
			"/image.png": {image, "image/png"},
			"/video.mp4": {video, "video/mp4"},
			"/audio.wav": {audio, "audio/wave"},
		}
		var downloads, uploads int
		var uploadedKeys []string
		handler := imageLogFetchTransport(func(req *http.Request) (*http.Response, error) {
			if req.Method == http.MethodGet {
				source, known := sources[req.URL.Path]
				if !known {
					return nil, fmt.Errorf("unexpected download %s", req.URL.Path)
				}
				downloads++
				return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {source.contentType}}, Body: io.NopCloser(bytes.NewReader(source.body)), Request: req}, nil
			}
			content, err := io.ReadAll(req.Body)
			require.NoError(t, err)
			uploads++
			uploadedKeys = append(uploadedKeys, strings.TrimPrefix(req.URL.Path, "/"))
			header := make(http.Header)
			header.Set("x-cos-hash-crc64ecma", strconv.FormatUint(crc64.Checksum(content, crc64.MakeTable(crc64.ECMA)), 10))
			return &http.Response{StatusCode: http.StatusOK, Header: header, Body: io.NopCloser(strings.NewReader("")), Request: req}, nil
		})
		service.GetHttpClient().Transport = handler
		previousDefault := http.DefaultTransport
		http.DefaultTransport = handler
		t.Cleanup(func() { http.DefaultTransport = previousDefault })

		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", nil)
		c.Set("task_request", map[string]any{"model": "minimax-h3-flash", "seconds": 4, "prompt": "a cat",
			"reference_images": []string{"https://media.example/image.png"},
			"reference_video":  "https://media.example/video.mp4",
			"reference_audio":  []string{"https://media.example/audio.wav"},
		})
		service.PrepareTaskVideoReferences(c, &relaycommon.RelayInfo{OriginModelName: "minimax-h3-flash", UserId: 7, TaskRelayInfo: &relaycommon.TaskRelayInfo{Action: "video_generation"}})
		prepared, exists := c.Get(service.TaskVideoRequestSnapshotKey)
		require.True(t, exists)
		snapshot := prepared.(*model.VideoRequestSnapshot)
		require.Len(t, snapshot.Content, 4)
		var stored []string
		for _, content := range snapshot.Content {
			if strings.HasPrefix(content.URL, service.COSObjectKeyReferencePrefix) {
				stored = append(stored, content.URL)
			}
		}
		require.Len(t, stored, 3)
		assert.Equal(t, 3, downloads, "each reference URL is fetched once")
		assert.Equal(t, 3, uploads, "each reference URL is archived once")
		for _, key := range uploadedKeys {
			assert.Contains(t, stored, service.COSObjectKeyReferencePrefix+key)
		}

		// A material-upload handle is no longer a supported reference, so the
		// host leaves it untouched instead of resolving another task's asset.
		c2, _ := gin.CreateTestContext(httptest.NewRecorder())
		c2.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", nil)
		c2.Set("task_request", map[string]any{"model": "minimax-h3-flash", "seconds": 4, "prompt": "a cat",
			"reference_images": []string{"task_retired_upload"},
		})
		service.PrepareTaskVideoReferences(c2, &relaycommon.RelayInfo{OriginModelName: "minimax-h3-flash", UserId: 7, TaskRelayInfo: &relaycommon.TaskRelayInfo{Action: "video_generation"}})
		retired, exists := c2.Get(service.TaskVideoRequestSnapshotKey)
		require.True(t, exists)
		retiredSnapshot := retired.(*model.VideoRequestSnapshot)
		require.Len(t, retiredSnapshot.Content, 2)
		assert.Equal(t, "task_retired_upload", retiredSnapshot.Content[1].URL)
		assert.Equal(t, 3, downloads, "an unknown handle must not trigger a fetch")
	})
	for range 2 {
		require.NoError(t, db.AutoMigrate(&model.Task{}))
	}
}
