package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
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
