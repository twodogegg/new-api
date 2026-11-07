package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	pluginruntime "github.com/QuantumNous/new-api/pkg/jsplugin"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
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
	ctx.Params = gin.Params{{Key: "video_id", Value: "public-task"}}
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
	ctx.Params = gin.Params{{Key: "video_id", Value: "public-task"}}
	ctx.Set("id", 1)

	CancelVideoTask(ctx)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, `{"id":"public-task","action":"delete","status":"succeeded"}`, recorder.Body.String())
}

func TestCancelVideoTaskCancelsPluginTask(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Task{}))

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/task/cancel", r.URL.Path)
		_, _ = w.Write([]byte(`{"code":0,"msg":"success"}`))
	}))
	defer upstream.Close()

	const pluginKey = "cancel-test-plugin"
	t.Cleanup(func() { pluginruntime.DefaultRegistry.Unregister(pluginKey) })
	source := `
export const meta = {apiVersion:1,key:"cancel-test-plugin",name:"Cancel Test",version:"1.0.0",author:{name:"Test"},models:["cancel-v1"],fetchMode:"per_task"};
export function buildSubmitRequest(ctx){return {url:ctx.baseUrl+"/submit"}}
export function parseSubmitResponse(){return {taskId:"up-1"}}
export function buildQueryRequest(){return {url:"https://example.com"}}
export function parseTaskResult(){return {status:"SUCCESS"}}
export function buildCancelRequest(ctx){return {url:ctx.baseUrl+"/task/cancel",method:"POST",body:{apiKey:ctx.apiKey,taskId:ctx.taskId}}}
export function parseCancelResponse(ctx,body){if(body.code!==0){throw new Error("rejected")}return {action:"cancel",status:"cancelled"}}
`
	_, err := pluginruntime.DefaultRegistry.Register(source, pluginruntime.Options{})
	require.NoError(t, err)

	channel := &model.Channel{
		Type:    constant.ChannelTypeTaskPlugin,
		Key:     "channel-key",
		BaseURL: common.GetPointer(upstream.URL),
		Models:  "cancel-v1",
		Group:   "default",
	}
	channel.SetSetting(kitdto.ChannelSettings{TaskPluginKey: pluginKey})
	require.NoError(t, db.Create(channel).Error)

	task := &model.Task{
		TaskID:    "public-task",
		UserId:    1,
		ChannelId: channel.Id,
		Platform:  constant.TaskPlatform(pluginKey),
		Status:    model.TaskStatusInProgress,
		Progress:  "10%",
		PrivateData: model.TaskPrivateData{
			UpstreamTaskID: "up-1",
			Key:            "stored-task-key",
		},
	}
	require.NoError(t, task.Insert())

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodDelete, "/v1/videos/public-task", nil)
	ctx.Params = gin.Params{{Key: "video_id", Value: "public-task"}}
	ctx.Set("id", 1)

	CancelVideoTask(ctx)

	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.JSONEq(t, `{"id":"public-task","action":"cancel","status":"cancelled"}`, recorder.Body.String())

	var reloaded model.Task
	require.NoError(t, db.First(&reloaded, task.ID).Error)
	require.Equal(t, string(model.TaskStatusFailure), string(reloaded.Status))
	require.Equal(t, "cancelled by user", reloaded.FailReason)
	require.Equal(t, "100%", reloaded.Progress)
}

func TestCancelVideoTaskRejectsPluginWithoutCancelHooks(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Task{}))

	const pluginKey = "cancel-unsupported-plugin"
	t.Cleanup(func() { pluginruntime.DefaultRegistry.Unregister(pluginKey) })
	source := `
export const meta = {apiVersion:1,key:"cancel-unsupported-plugin",name:"No Cancel",version:"1.0.0",author:{name:"Test"},models:["plain-v1"],fetchMode:"per_task"};
export function buildSubmitRequest(ctx){return {url:ctx.baseUrl+"/submit"}}
export function parseSubmitResponse(){return {taskId:"up-1"}}
export function buildQueryRequest(){return {url:"https://example.com"}}
export function parseTaskResult(){return {status:"SUCCESS"}}
`
	_, err := pluginruntime.DefaultRegistry.Register(source, pluginruntime.Options{})
	require.NoError(t, err)

	channel := &model.Channel{
		Type:    constant.ChannelTypeTaskPlugin,
		Key:     "channel-key",
		BaseURL: common.GetPointer("https://provider.example"),
		Models:  "plain-v1",
		Group:   "default",
	}
	channel.SetSetting(kitdto.ChannelSettings{TaskPluginKey: pluginKey})
	require.NoError(t, db.Create(channel).Error)

	task := &model.Task{
		TaskID:    "public-task",
		UserId:    1,
		ChannelId: channel.Id,
		Platform:  constant.TaskPlatform(pluginKey),
		Status:    model.TaskStatusInProgress,
		PrivateData: model.TaskPrivateData{
			UpstreamTaskID: "up-1",
		},
	}
	require.NoError(t, task.Insert())

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodDelete, "/v1/videos/public-task", nil)
	ctx.Params = gin.Params{{Key: "video_id", Value: "public-task"}}
	ctx.Set("id", 1)

	CancelVideoTask(ctx)

	require.Equal(t, http.StatusNotImplemented, recorder.Code)
	require.Contains(t, recorder.Body.String(), "task_cancellation_not_supported")
}
