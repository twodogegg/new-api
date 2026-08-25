package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCancelVideoTaskCancelsH3Task(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Task{}))

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodDelete, r.Method)
		require.Equal(t, "/v2/video_generation/upstream-task", r.URL.Path)
		require.Equal(t, "Bearer stored-task-key", r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`{"task_id":"upstream-task","action":"cancel","status":"cancelled"}`))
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
		Status:    model.TaskStatusQueued,
		Progress:  "0%",
		PrivateData: model.TaskPrivateData{
			UpstreamTaskID: "upstream-task",
			Key:            "stored-task-key",
		},
	}
	require.NoError(t, task.Insert())

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodDelete, "/v1/videos/public-task", nil)
	ctx.Params = gin.Params{{Key: "task_id", Value: "public-task"}}
	ctx.Set("id", 1)

	CancelVideoTask(ctx)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, `{"id":"public-task","action":"cancel","status":"cancelled"}`, recorder.Body.String())

	var reloaded model.Task
	require.NoError(t, db.First(&reloaded, task.ID).Error)
	require.Equal(t, string(model.TaskStatusFailure), string(reloaded.Status))
	require.Equal(t, "100%", reloaded.Progress)
	require.Equal(t, "cancelled by user", reloaded.FailReason)
}

func TestCancelVideoTaskDeletesCompletedH3Task(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Task{}))

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodDelete, r.Method)
		require.Equal(t, "/v2/video_generation/upstream-task", r.URL.Path)
		_, _ = w.Write([]byte(`{"task_id":"upstream-task","action":"delete","status":"succeeded"}`))
	}))
	defer upstream.Close()

	channel := &model.Channel{
		Type:    constant.ChannelTypeMiniMax,
		BaseURL: common.GetPointer(upstream.URL),
		Models:  "MiniMax-H3",
		Group:   "default",
	}
	require.NoError(t, db.Create(channel).Error)

	task := &model.Task{
		TaskID:     "public-task",
		UserId:     1,
		ChannelId:  channel.Id,
		Platform:   constant.TaskPlatformMiniMaxV2,
		Status:     model.TaskStatusSuccess,
		Progress:   "100%",
		FinishTime: 1,
		PrivateData: model.TaskPrivateData{
			UpstreamTaskID: "upstream-task",
		},
	}
	require.NoError(t, task.Insert())

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodDelete, "/v1/videos/public-task", nil)
	ctx.Params = gin.Params{{Key: "task_id", Value: "public-task"}}
	ctx.Set("id", 1)

	CancelVideoTask(ctx)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, `{"id":"public-task","action":"delete","status":"succeeded"}`, recorder.Body.String())
}
