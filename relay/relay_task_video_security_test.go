package relay

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsH3SecondSamplingResolution(t *testing.T) {
	for _, resolution := range []string{"480P", "768P", "1080P", "2K"} {
		if !isH3SecondSamplingResolution(resolution) {
			t.Errorf("%s should be supported", resolution)
		}
	}
	if isH3SecondSamplingResolution("4K") {
		t.Error("4K should not be supported")
	}
}

func TestResolveSecondSamplingAfterBodyWasCached(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos/task_123/second-sampling", strings.NewReader(`{"target_resolution":"4K"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "video_id", Value: "task_123"}}
	defer common.CleanupBodyStorage(c)
	_, err := common.GetBodyStorage(c)
	require.NoError(t, err)

	taskErr := ResolveOriginTask(c, &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}})

	require.NotNil(t, taskErr)
	require.Equal(t, "invalid_target_resolution", taskErr.Code)
}

func TestResolveOriginTaskBoundsContinuationDurationBeforeLookup(t *testing.T) {
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest(http.MethodPost, "/v1/videos/task_123/continue", strings.NewReader(`{"content":[{"type":"text","text":"continue"}],"duration":0,"model":"MiniMax-H3"}`))
	context.Request.Header.Set("Content-Type", "application/json")
	context.Params = gin.Params{{Key: "task_id", Value: "task_123"}}
	defer common.CleanupBodyStorage(context)

	taskErr := ResolveOriginTask(context, &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}})

	require.NotNil(t, taskErr)
	require.Equal(t, "invalid_duration", taskErr.Code)
}

func TestResolveContinuationBindsOriginChannelSettings(t *testing.T) {
	db := setupRelayChannelDB(t)
	require.NoError(t, db.AutoMigrate(&model.Task{}))
	setting := `{"task_prompt_optimizer":{"enabled":true,"models":["h3-opt"]}}`
	channel := &model.Channel{Name: "origin", Key: "test-key", Status: common.ChannelStatusEnabled, Type: constant.ChannelTypeDoubaoVideo, Setting: &setting}
	require.NoError(t, db.Create(channel).Error)
	task := &model.Task{UserId: 1, TaskID: "task-origin", ChannelId: channel.Id, Status: model.TaskStatusSuccess, PrivateData: model.TaskPrivateData{UpstreamTaskID: "upstream-origin"}}
	task.Properties.OriginModelName = "h3-opt"
	require.NoError(t, db.Create(task).Error)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos/task-origin/continue", strings.NewReader(`{"duration":5,"content":[{"type":"text","text":"A bird flies."}]}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "video_id", Value: "task-origin"}}
	defer common.CleanupBodyStorage(c)
	info := &relaycommon.RelayInfo{UserId: 1, TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
	require.Nil(t, ResolveOriginTask(c, info))
	settings, ok := common.GetContextKeyType[kitdto.ChannelSettings](c, constant.ContextKeyChannelSetting)
	require.True(t, ok)
	require.NotNil(t, settings.TaskPromptOptimizer)
	assert.True(t, settings.TaskPromptOptimizer.AppliesTo("h3-opt"))
}

func TestRelayTaskSubmitRejectsNonUnifiedChannelOnV1Videos(t *testing.T) {
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", strings.NewReader(`{}`))
	context.Set(string(constant.ContextKeyChannelType), constant.ChannelTypeOpenAI)

	result, taskErr := RelayTaskSubmit(context, &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}})

	assert.Nil(t, result)
	require.NotNil(t, taskErr)
	assert.Equal(t, "unsupported_video_channel", taskErr.Code)
}

func TestTaskModel2DtoRedactsUpstreamVideoTaskIDs(t *testing.T) {
	for _, channelType := range []int{constant.ChannelTypeMAIToken, constant.ChannelTypeDoubaoVideo} {
		t.Run(constant.GetChannelTypeName(channelType), func(t *testing.T) {
			task := &model.Task{
				TaskID:   "task_public",
				Platform: constant.TaskPlatform(strconv.Itoa(channelType)),
				Data:     []byte(`{"id":"upstream_id","task_id":"upstream_task_id","status":"queued"}`),
				PrivateData: model.TaskPrivateData{
					UpstreamTaskID: "upstream_private_id",
				},
			}

			dto := TaskModel2Dto(task)
			var data map[string]interface{}
			require.NoError(t, common.Unmarshal(dto.Data, &data))
			assert.Equal(t, "task_public", data["id"])
			assert.Equal(t, "task_public", data["task_id"])
			assert.NotContains(t, string(dto.Data), "upstream")
			assert.Equal(t, "upstream_private_id", task.GetUpstreamTaskID())
		})
	}
}

func TestRedactVideoResponseBodyFailsClosed(t *testing.T) {
	assert.Nil(t, redactVideoResponseBody([]byte(`{"id":`), "task_public"))
}

func TestRedactVideoResponseBodyRecursivelyRedactsNestedIDs(t *testing.T) {
	data := redactVideoResponseBody([]byte(`{
		"data":{"id":"upstream_data","response":{"task_id":"upstream_response"}},
		"items":[{"id":"upstream_array"},[{"task_id":"upstream_deep"}]]
	}`), "task_public")

	require.NotNil(t, data)
	assert.NotContains(t, string(data), "upstream")
	assert.Equal(t, 4, strings.Count(string(data), "task_public"))
}

func TestTaskModel2AdminDetailDtoDoesNotExposeUpstreamKey(t *testing.T) {
	task := &model.Task{
		TaskID:   "task_public",
		Platform: constant.TaskPlatform(strconv.Itoa(constant.ChannelTypeNoToken)),
		Data:     []byte(`{"content":{"video_url":"https://cdn.example.com/video.mp4?X-Tos-Credential=temporary-credential&X-Tos-Signature=temporary-signature"},"x-api-key":"header-key-must-not-leak","diagnostic":"Authorization: Bearer bearer-secret-must-not-leak"}`),
		PrivateData: model.TaskPrivateData{
			Key:              "upstream-key-must-not-leak",
			UpstreamTaskID:   "upstream_task_id",
			ResultURL:        "https://cdn.example.com/video.mp4?X-Tos-Signature=temporary-result-signature",
			LastPollingError: "upstream error: Authorization: Bearer polling-secret-must-not-leak",
			VideoRequest: &model.VideoRequestSnapshot{
				Prompt:        "保留完整提示词",
				Ratio:         "16:9",
				GuidanceScale: common.GetPointer(7.5),
			},
		},
	}

	detail := TaskModel2AdminDetailDto(task)
	body, err := common.Marshal(detail)

	require.NoError(t, err)
	assert.Equal(t, "upstream_task_id", detail.UpstreamTaskID)
	assert.Equal(t, "保留完整提示词", detail.Request.Prompt)
	assert.Equal(t, "16:9", detail.Request.Ratio)
	require.NotNil(t, detail.Request.GuidanceScale)
	assert.Equal(t, 7.5, *detail.Request.GuidanceScale)
	assert.NotContains(t, string(body), "upstream-key-must-not-leak")
	assert.NotContains(t, string(body), "temporary-credential")
	assert.NotContains(t, string(body), "temporary-signature")
	assert.NotContains(t, string(body), "temporary-result-signature")
	assert.NotContains(t, string(body), "header-key-must-not-leak")
	assert.NotContains(t, string(body), "bearer-secret-must-not-leak")
	assert.NotContains(t, string(body), "polling-secret-must-not-leak")
}
