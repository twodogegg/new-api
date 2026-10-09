package plugins_test

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	taskplugin "github.com/QuantumNous/new-api/relay/channel/task/jsplugin"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newRunningHubPlugin(t *testing.T) *jsplugin.LoadedPlugin {
	t.Helper()
	source, err := os.ReadFile("custom/runninghub-h3/plugin.js")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().Register(string(source), jsplugin.Options{Key: "runninghub-h3"})
	require.NoError(t, err)
	return plugin
}

func TestRunningHubVideoSubmission(t *testing.T) {
	plugin := newRunningHubPlugin(t)
	channel := &model.Channel{Type: constant.ChannelTypeTaskPlugin}
	channel.SetSetting(kitdto.ChannelSettings{TaskPluginKey: plugin.Meta.Key})
	filters := []dto.ChannelFilter{
		{Kind: dto.FilterRequestPath, RequestPath: "/v1/videos", TaskPluginKey: plugin.Meta.Key},
		{Kind: dto.FilterTaskPluginIdentity, TaskPluginKey: plugin.Meta.Key},
	}
	allowed, _ := model.ChannelSatisfiesFilters(channel, "runninghub-minimax-h3", filters)
	require.True(t, allowed, "the video path must admit its bound task plugin")
	channel.SetSetting(kitdto.ChannelSettings{TaskPluginKey: "different-provider"})
	allowed, _ = model.ChannelSatisfiesFilters(channel, "runninghub-minimax-h3", filters)
	assert.False(t, allowed, "the path exemption must not admit another provider")
	filters[0].TaskPluginKey = ""
	allowed, _ = model.ChannelSatisfiesFilters(channel, "runninghub-minimax-h3", filters)
	assert.False(t, allowed, "unclaimed video requests must still use a unified-video channel")
	decoded, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
		"model": "client-alias", "upstreamModel": "runninghub-minimax-h3",
		"body": map[string]any{"kind": "json", "value": map[string]any{
			"model": "client-alias", "prompt": "<Picture 1> walks through a garden", "seconds": "10",
			"reference_images": []any{"api/reference.jpg"},
		}},
	})
	require.NoError(t, err)
	intent := alibabaObject(t, decoded)
	assert.Equal(t, "client-alias", intent["model"])
	ctx := map[string]any{"baseUrl": "https://www.runninghub.cn/", "apiKey": "test-vendor-key", "requestBody": intent["requestBody"]}
	value, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
	require.NoError(t, err)
	descriptor := alibabaObject(t, value)
	assert.Equal(t, "https://www.runninghub.cn/task/openapi/ai-app/run", descriptor["url"])
	assert.Equal(t, "POST", descriptor["method"])
	assert.NotContains(t, descriptor["headers"], "Authorization")
	body := descriptor["body"].(map[string]any)
	assert.Equal(t, "2093984226331938818", body["webappId"])
	assert.Equal(t, "test-vendor-key", body["apiKey"])
	nodes := body["nodeInfoList"].([]any)
	require.Len(t, nodes, 15)
	assert.Equal(t, map[string]any{"nodeId": "259", "fieldName": "value", "fieldValue": "10"}, nodes[3])
	assert.Equal(t, map[string]any{"nodeId": "51", "fieldName": "image", "fieldValue": "api/reference.jpg"}, nodes[5])
	assert.Equal(t, "None", nodes[6].(map[string]any)["fieldValue"])
	assert.Equal(t, "None", nodes[14].(map[string]any)["fieldValue"])
	assert.Equal(t, "1", nodes[4].(map[string]any)["fieldValue"])

	value, err = plugin.Engine.Call(t.Context(), "parseSubmitResponse", ctx, map[string]any{
		"body": map[string]any{"code": 0, "data": map[string]any{"taskId": "2108562974439596034", "taskStatus": "QUEUED"}},
	})
	require.NoError(t, err)
	parsed := alibabaObject(t, value)
	assert.Equal(t, "2108562974439596034", parsed["taskId"])
	assert.Equal(t, map[string]any{"seconds": float64(10)}, parsed["state"])
	assert.Equal(t, map[string]any{"status": "QUEUED"}, parsed["taskData"])
	value, err = plugin.Engine.Call(t.Context(), "buildQueryRequest", map[string]any{
		"baseUrl": "https://www.runninghub.cn", "apiKey": "test-vendor-key", "taskId": parsed["taskId"],
	})
	require.NoError(t, err)
	query := alibabaObject(t, value)
	assert.Equal(t, "https://www.runninghub.cn/openapi/v2/query", query["url"])
	assert.Equal(t, map[string]any{"taskId": "2108562974439596034"}, query["body"])
	assert.Equal(t, "Bearer test-vendor-key", query["headers"].(map[string]any)["Authorization"])
	assert.NotContains(t, query["body"], "apiKey")

	// RunningHub documents no prompt length cap; preserve long UTF-16 input.
	prompt := strings.Repeat("猫🐈", 3000)
	for _, tc := range []struct {
		megapixels float64
		upstream   string
	}{{0.1, "0.1"}, {1, "1"}} {
		decoded, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
			"model": "runninghub-minimax-h3", "body": map[string]any{"kind": "json", "value": map[string]any{
				"prompt": prompt, "megapixels": tc.megapixels,
			}},
		})
		require.NoError(t, err)
		value, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"baseUrl": "https://www.runninghub.cn", "apiKey": "test-vendor-key", "requestBody": alibabaObject(t, decoded)["requestBody"],
		})
		require.NoError(t, err)
		nodes := alibabaObject(t, value)["body"].(map[string]any)["nodeInfoList"].([]any)
		assert.Equal(t, prompt, nodes[0].(map[string]any)["fieldValue"])
		assert.Equal(t, tc.upstream, nodes[1].(map[string]any)["fieldValue"])
	}
}

func TestRunningHubRejectsInvalidInputBeforeSubmission(t *testing.T) {
	plugin := newRunningHubPlugin(t)
	for _, tc := range []struct {
		name  string
		field string
		value any
	}{
		{"blank prompt", "prompt", " \n\t"},
		{"non-string prompt", "prompt", 123},
		{"duration too low", "seconds", 0},
		{"duration too high", "seconds", relaycommon.MaxTaskDurationSeconds + 1},
		{"fractional duration", "seconds", 4.5},
		{"boolean duration", "seconds", true},
		{"blank duration", "seconds", ""},
		{"raw billing override", "nodeInfoList", []any{}},
		{"different workflow", "webappId", "other"},
		{"client credentials", "apiKey", "client-key"},
		{"URL instead of uploaded file", "reference_images", []any{"https://example.com/image.jpg"}},
		{"local file instead of uploaded file", "reference_images", []any{"../image.jpg"}},
		{"too many references", "reference_images", []any{"1.jpg", "2.jpg", "3.jpg", "4.jpg", "5.jpg", "6.jpg", "7.jpg"}},
		{"resolution too small", "megapixels", 0.09},
		{"resolution too large", "megapixels", 1.1},
		{"upscale too large", "upscale", 3},
		{"unknown aspect ratio", "aspect_ratio", "adaptive"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := map[string]any{"model": "runninghub-minimax-h3", "prompt": "a garden", tc.field: tc.value}
			_, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
				"model": "runninghub-minimax-h3", "body": map[string]any{"kind": "json", "value": body},
			})
			require.Error(t, err)
			_, err = plugin.Engine.Call(t.Context(), "extractUsage", map[string]any{"requestBody": body})
			require.Error(t, err)
		})
	}
	for _, body := range []map[string]any{
		{"code": 1007, "data": map[string]any{"taskId": "123"}},
		{"code": 0, "data": map[string]any{"taskId": ""}},
		{"code": 0, "data": map[string]any{"taskId": float64(2108562974439596034)}},
	} {
		_, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse", map[string]any{"requestBody": map[string]any{"prompt": "a garden"}}, map[string]any{"body": body})
		require.Error(t, err)
	}
}

func TestRunningHubPollingAndPerSecondSettlement(t *testing.T) {
	plugin := newRunningHubPlugin(t)
	const expression = `tier("base", u("seconds") * 0.06)`
	schema, _ := plugin.Meta.UsageForModel("runninghub-minimax-h3")
	require.NoError(t, billing_setting.SmokeTestTaskExpr(expression, schema))
	adaptor := taskplugin.New(plugin)
	adaptor.Init(&relaycommon.RelayInfo{
		ChannelMeta:     &relaycommon.ChannelMeta{ChannelBaseUrl: "https://www.runninghub.cn", ApiKey: "test-vendor-key", UpstreamModelName: "runninghub-minimax-h3"},
		OriginModelName: "runninghub-minimax-h3",
	})
	for _, tc := range []struct {
		name   string
		body   string
		status string
	}{
		{"queued", `{"status":"QUEUED"}`, "QUEUED"},
		{"running", `{"status":"RUNNING"}`, "IN_PROGRESS"},
		{"failed", `{"status":"FAILED","errorCode":"1000","errorMessage":"vendor diagnostics"}`, "FAILURE"},
		{"unknown", `{"status":"NEW_STATUS"}`, "UNKNOWN"},
		{"missing video", `{"status":"SUCCESS","results":[]}`, "UNKNOWN"},
		{"success", `{"status":"SUCCESS","results":[{"url":"https://cdn.example/video.mp4","outputType":"mp4"}],"usage":{"consumeMoney":"0.55","taskCostTime":"495"}}`, "SUCCESS"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			task := &model.Task{
				TaskID: "task_public", Action: "video_generation", Data: []byte(tc.body),
				Properties:  model.Properties{OriginModelName: "runninghub-minimax-h3", UpstreamModelName: "runninghub-minimax-h3"},
				PrivateData: model.TaskPrivateData{PluginState: []byte(`{"seconds":10}`)},
			}
			result, err := adaptor.ParseTaskResult(task, &http.Response{StatusCode: http.StatusOK, Header: make(http.Header)}, []byte(tc.body))
			require.NoError(t, err)
			assert.Equal(t, tc.status, result.Status)
			if tc.status != "SUCCESS" {
				assert.Empty(t, result.UsageFacts)
				return
			}
			assert.Equal(t, map[string]any{"seconds": float64(10)}, result.UsageFacts)
			settlement, _, err := service.EvaluateTaskCompletionUsage(&billingexpr.BillingSnapshot{
				ExprString: expression, GroupRatio: 1, QuotaPerUnit: 500000, TaskUsageBilling: true,
				UsageFacts: map[string]any{"seconds": float64(10)},
			}, result.UsageFacts)
			require.NoError(t, err)
			assert.Equal(t, 300000, settlement.ActualQuotaAfterGroup) // $0.60, not 495 GPU seconds or the vendor's $0.55.
			var data any
			require.NoError(t, common.UnmarshalJsonStr(tc.body, &data))
			content, err := plugin.Engine.Call(t.Context(), "buildContentRequest", map[string]any{
				"artifactKey": "video", "data": data, "clientRequest": map[string]any{"method": "GET"},
			})
			require.NoError(t, err)
			assert.Equal(t, map[string]any{"url": "https://cdn.example/video.mp4", "method": "GET", "credentialless": true}, alibabaObject(t, content))
			rendered, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "render"}, map[string]any{}, map[string]any{"status": "SUCCESS", "data": data})
			require.NoError(t, err)
			assert.Equal(t, map[string]any{"object": "video", "video_url": "https://cdn.example/video.mp4"}, alibabaObject(t, rendered))
		})
	}
}
