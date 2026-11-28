package plugins_test

import (
	"maps"
	"net/http"
	"net/http/httptest"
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
	allowed, _ := model.ChannelSatisfiesFilters(channel, "minimax-h3-standard", filters)
	require.True(t, allowed, "the video path must admit its bound task plugin")
	channel.SetSetting(kitdto.ChannelSettings{TaskPluginKey: "different-provider"})
	allowed, _ = model.ChannelSatisfiesFilters(channel, "minimax-h3-standard", filters)
	assert.False(t, allowed, "the path exemption must not admit another provider")
	filters[0].TaskPluginKey = ""
	allowed, _ = model.ChannelSatisfiesFilters(channel, "minimax-h3-standard", filters)
	assert.False(t, allowed, "unclaimed video requests must still use a unified-video channel")
	decoded, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
		"model": "client-alias", "upstreamModel": "minimax-h3-standard",
		"body": map[string]any{"kind": "json", "value": map[string]any{
			"model": "client-alias", "prompt": "<Picture 1> walks through a garden", "seconds": "10",
			"reference_images": []any{"https://cdn.example/reference.jpg"},
		}},
	})
	require.NoError(t, err)
	intent := alibabaObject(t, decoded)
	assert.Equal(t, "client-alias", intent["model"])
	ctx := map[string]any{"baseUrl": "https://www.runninghub.cn/", "apiKey": "test-vendor-key", "requestBody": intent["requestBody"]}
	value, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
	require.NoError(t, err)
	descriptor := alibabaObject(t, value)
	assert.Equal(t, "https://www.runninghub.cn/openapi/v2/run/ai-app/2110357037929558018", descriptor["url"])
	assert.Equal(t, "POST", descriptor["method"])
	assert.Equal(t, "Bearer test-vendor-key", descriptor["headers"].(map[string]any)["Authorization"])
	body := descriptor["body"].(map[string]any)
	assert.Equal(t, "plus", body["instanceType"])
	assert.NotContains(t, body, "usePersonalQueue")
	assert.NotContains(t, body, "apiKey")
	assert.NotContains(t, body, "webappId")
	nodes := body["nodeInfoList"].([]any)
	require.Len(t, nodes, 16)
	assert.Equal(t, map[string]any{"nodeId": "259", "fieldName": "value", "fieldValue": "10"}, nodes[3])
	assert.Equal(t, map[string]any{"nodeId": "261", "fieldName": "scheduler", "fieldValue": "simple"}, nodes[4])
	assert.Equal(t, map[string]any{"nodeId": "261", "fieldName": "steps", "fieldValue": "12"}, nodes[5])
	assert.Equal(t, map[string]any{"nodeId": "51", "fieldName": "image", "fieldValue": "https://cdn.example/reference.jpg"}, nodes[6])
	assert.Equal(t, "None", nodes[7].(map[string]any)["fieldValue"])
	assert.Equal(t, "None", nodes[15].(map[string]any)["fieldValue"])

	value, err = plugin.Engine.Call(t.Context(), "parseSubmitResponse", ctx, map[string]any{
		"body": map[string]any{"taskId": "2108562974439596034", "status": "QUEUED"},
	})
	require.NoError(t, err)
	parsed := alibabaObject(t, value)
	assert.Equal(t, "2108562974439596034", parsed["taskId"])
	assert.Equal(t, map[string]any{"seconds": float64(10)}, parsed["state"])
	assert.Equal(t, map[string]any{"taskId": "2108562974439596034", "status": "QUEUED"}, parsed["taskData"])
	value, err = plugin.Engine.Call(t.Context(), "buildQueryRequest", map[string]any{
		"baseUrl": "https://www.runninghub.cn", "apiKey": "test-vendor-key", "taskId": parsed["taskId"],
	})
	require.NoError(t, err)
	query := alibabaObject(t, value)
	assert.Equal(t, "https://www.runninghub.cn/openapi/v2/query", query["url"])
	assert.Equal(t, map[string]any{"taskId": "2108562974439596034"}, query["body"])
	assert.Equal(t, "Bearer test-vendor-key", query["headers"].(map[string]any)["Authorization"])
	assert.NotContains(t, query["body"], "apiKey")

	// Preserve long UTF-16 input and run both accepted presets at 480P.
	prompt := strings.Repeat("猫🐈", 3000)
	for _, tc := range []struct {
		modelName, resolution string
		megapixels            any
	}{
		{"minimax-h3-standard", "480", "0.4"},
		{"minimax-h3-standard", "768", "0.4"},
		{"minimax-h3-flash", "480", float64(480)},
		{"minimax-h3-flash", "768", float64(480)},
	} {
		for _, ratio := range []string{"16:9", "9:16"} {
			decoded, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
				"model": tc.modelName, "body": map[string]any{"kind": "json", "value": map[string]any{"prompt": prompt, "resolution": tc.resolution, "aspect_ratio": ratio}},
			})
			require.NoError(t, err)
			value, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{"baseUrl": "https://www.runninghub.cn", "apiKey": "test-vendor-key", "requestBody": alibabaObject(t, decoded)["requestBody"]})
			require.NoError(t, err)
			nodes := alibabaObject(t, value)["body"].(map[string]any)["nodeInfoList"].([]any)
			assert.Equal(t, prompt, nodes[0].(map[string]any)["fieldValue"])
			if tc.modelName == "minimax-h3-standard" || ratio == "9:16" {
				assert.Equal(t, tc.megapixels, nodes[1].(map[string]any)["fieldValue"])
			}
			if tc.modelName == "minimax-h3-flash" {
				const longSide = float64(864)
				if ratio == "9:16" {
					assert.Equal(t, longSide, nodes[2].(map[string]any)["fieldValue"])
				} else {
					assert.Equal(t, longSide, nodes[1].(map[string]any)["fieldValue"])
					assert.Equal(t, tc.megapixels, nodes[2].(map[string]any)["fieldValue"])
				}
			}
			if tc.modelName == "minimax-h3-standard" {
				assert.Equal(t, "simple", nodes[4].(map[string]any)["fieldValue"])
				assert.Equal(t, "12", nodes[5].(map[string]any)["fieldValue"])
			}
		}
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
		{"retired asset handle", "reference_images", []any{"task_EXAMPLE_UPLOAD"}},
		{"vendor file name instead of URL", "reference_images", []any{"api/reference.jpg"}},
		{"local file instead of URL", "reference_images", []any{"../image.jpg"}},
		{"non-http scheme", "reference_images", []any{"ftp://cdn.example/image.jpg"}},
		{"blank url", "reference_images", []any{" \n"}},
		{"non-string url", "reference_images", []any{42}},
		{"too many references", "reference_images", []any{"https://cdn.example/1.jpg", "https://cdn.example/2.jpg", "https://cdn.example/3.jpg", "https://cdn.example/4.jpg", "https://cdn.example/5.jpg", "https://cdn.example/6.jpg", "https://cdn.example/7.jpg"}},
		{"resolution unsupported", "resolution", "720"},
		{"resolution numeric", "resolution", 480},
		{"raw megapixels", "megapixels", 0.17},
		{"resolution too large", "megapixels", 1.1},
		{"upscale too large", "upscale", 3},
		{"unknown aspect ratio", "aspect_ratio", "adaptive"},
		{"removed instance selector", "instance_type", "plus"},
		{"removed queue selector", "use_personal_queue", false},
		{"square aspect ratio", "aspect_ratio", "1:1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := map[string]any{"model": "minimax-h3-standard", "prompt": "a garden", tc.field: tc.value}
			_, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
				"model": "minimax-h3-standard", "body": map[string]any{"kind": "json", "value": body},
			})
			require.Error(t, err)
			clientErr := service.TaskErrorWrapperLocal(err, "plugin_request_invalid", 400)
			assert.NotContains(t, strings.ToLower(clientErr.Message), "runninghub")
			assert.NotContains(t, clientErr.Message, "\n")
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
	_, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse", map[string]any{"requestBody": map[string]any{"prompt": "a garden"}}, map[string]any{
		"body": map[string]any{"errorCode": "INSUFFICIENT_BALANCE", "errorMessage": "Account balance is insufficient"},
	})
	require.ErrorContains(t, err, "Video submission failed: code INSUFFICIENT_BALANCE - Account balance is insufficient")
}

func TestRunningHubPollingAndPerSecondSettlement(t *testing.T) {
	plugin := newRunningHubPlugin(t)
	const expression = `tier("base", u("seconds") * 0.06)`
	schema, _ := plugin.Meta.UsageForModel("minimax-h3-standard")
	require.NoError(t, billing_setting.SmokeTestTaskExpr(expression, schema))
	adaptor := taskplugin.New(plugin)
	adaptor.Init(&relaycommon.RelayInfo{
		ChannelMeta:     &relaycommon.ChannelMeta{ChannelBaseUrl: "https://www.runninghub.cn", ApiKey: "test-vendor-key", UpstreamModelName: "minimax-h3-standard"},
		OriginModelName: "minimax-h3-standard",
	})
	for _, tc := range []struct {
		name   string
		body   string
		status string
	}{
		{"queued", `{"status":"QUEUED"}`, "QUEUED"},
		{"running", `{"status":"RUNNING"}`, "IN_PROGRESS"},
		{"failed", `{"status":"FAILED","errorCode":"1000","errorMessage":"vendor diagnostics"}`, "FAILURE"},
		{"upstream cancelled", `{"status":"","errorCode":"1004","errorMessage":"Task not found, please check the task ID"}`, "FAILURE"},
		{"unknown", `{"status":"NEW_STATUS"}`, "UNKNOWN"},
		{"missing video", `{"status":"SUCCESS","results":[]}`, "UNKNOWN"}, {"success", `{"status":"SUCCESS","results":[{"url":"https://cdn.example/video.mp4","outputType":"mp4"}],"usage":{"consumeMoney":"0.55","taskCostTime":"495"}}`, "SUCCESS"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			task := &model.Task{
				TaskID: "task_public", Action: "video_generation", Data: []byte(tc.body),
				Properties:  model.Properties{OriginModelName: "minimax-h3-standard", UpstreamModelName: "minimax-h3-standard"},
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
			rendered, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "render"}, map[string]any{}, map[string]any{"task_id": "task_public", "status": "SUCCESS", "data": data})
			require.NoError(t, err)
			assert.Equal(t, map[string]any{"object": "video", "video_url": "/v1/videos/task_public/content"}, alibabaObject(t, rendered))
		})
	}
}

func TestRunningHubMediaReferences(t *testing.T) {
	plugin := newRunningHubPlugin(t)

	const (
		image = "https://media.example/uploads/reference.png"
		audio = "https://media.example/uploads/reference.flac"
		video = "https://media.example/uploads/reference.mp4"
	)
	decoded, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
		"model": "minimax-h3-standard", "body": map[string]any{"kind": "json", "value": map[string]any{
			"prompt": "<Picture 1> in a garden", "seconds": 4,
			"reference_images": []any{image}, "reference_audio": []any{audio}, "reference_video": video,
		}},
	})
	require.NoError(t, err)
	intent := alibabaObject(t, decoded)
	assert.NotContains(t, intent, "originTaskIds", "URL references must not demand an origin task or pin a channel")
	ctx := map[string]any{"baseUrl": "https://www.runninghub.cn", "apiKey": "test-vendor-key", "requestBody": intent["requestBody"]}
	value, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
	require.NoError(t, err)
	nodes := alibabaObject(t, value)["body"].(map[string]any)["nodeInfoList"].([]any)
	require.Len(t, nodes, 16)
	assert.Equal(t, image, nodes[6].(map[string]any)["fieldValue"])
	assert.Equal(t, audio, nodes[12].(map[string]any)["fieldValue"])
	assert.Equal(t, video, nodes[15].(map[string]any)["fieldValue"])
	for _, node := range append(nodes[7:12], nodes[13:15]...) {
		assert.Equal(t, "None", node.(map[string]any)["fieldValue"], "unused nodes stay cleared")
	}

	// The flash workflow accepts several videos.
	decoded, err = plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
		"model": "minimax-h3-flash", "body": map[string]any{"kind": "json", "value": map[string]any{
			"prompt": "a garden", "seconds": 4, "reference_videos": []any{video, "https://media.example/uploads/second.mp4"},
		}},
	})
	require.NoError(t, err)
	request := alibabaObject(t, decoded)["requestBody"].(map[string]any)
	assert.Equal(t, []any{video, "https://media.example/uploads/second.mp4"}, request["reference_videos"])
	value, err = plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
		"model": "minimax-h3-flash", "baseUrl": "https://www.runninghub.cn", "apiKey": "test-vendor-key", "requestBody": request,
	})
	require.NoError(t, err)
	submit := alibabaObject(t, value)["body"].(map[string]any)
	assert.Equal(t, "2121984535545368578", submit["workflowId"])
	nodes = submit["nodeInfoList"].([]any)
	require.Len(t, nodes, 6)
	assert.Equal(t, video, nodes[4].(map[string]any)["fieldValue"])
	assert.Equal(t, "https://media.example/uploads/second.mp4", nodes[5].(map[string]any)["fieldValue"])

	// An over-long URL is rejected before any billing reservation.
	_, err = plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
		"model": "minimax-h3-standard", "body": map[string]any{"kind": "json", "value": map[string]any{
			"prompt": "a garden", "seconds": 4, "reference_images": []any{"https://media.example/" + strings.Repeat("a", 2048)},
		}},
	})
	require.Error(t, err)
}

func TestRunningHubUploadedImageReference(t *testing.T) {
	plugin := newRunningHubPlugin(t)
	const assetID = "task_uploaded"
	upload, err := plugin.Engine.CallPath(t.Context(), "native", []string{"upload"}, map[string]any{
		"body": map[string]any{"kind": "multipart", "fields": map[string]any{"model": []string{"h3-nsfw"}},
			"files": []any{map[string]any{"field": "file", "filename": "cat.png", "mimeType": "image/png", "size": 100, "ref": "request_file:file"}}},
	})
	require.NoError(t, err)
	intent := alibabaObject(t, upload)
	assert.Equal(t, "h3-nsfw", intent["model"])
	ctx := map[string]any{"baseUrl": "https://www.runninghub.ai", "apiKey": "vendor-key", "action": intent["action"], "requestBody": intent["requestBody"], "publicTaskId": assetID}
	descriptor, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
	require.NoError(t, err)
	assert.Equal(t, "https://www.runninghub.ai/openapi/v2/media/upload/binary", alibabaObject(t, descriptor)["url"])
	const uploadedFile = "openapi/uploaded.png"
	parsed, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse", ctx, map[string]any{
		"body": map[string]any{"code": 0, "data": map[string]any{"fileName": uploadedFile, "type": "image"}},
	})
	require.NoError(t, err)
	asset := alibabaObject(t, parsed)["taskData"]
	rendered, err := plugin.Engine.CallPath(t.Context(), "native", []string{"uploaded"}, map[string]any{}, map[string]any{"task_id": assetID, "data": asset})
	require.NoError(t, err)
	assert.Equal(t, assetID, alibabaObject(t, rendered)["id"])

	const publicURL = "https://assets.example/public.png"
	const previewURL = "https://assets.example/uploaded-preview.png"
	decoded, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
		"model": "h3-nsfw-opt", "body": map[string]any{"kind": "json", "value": map[string]any{
			"prompt": "a cat", "images": []string{assetID, publicURL}, "reference_image_previews": []string{previewURL, publicURL},
		}},
	})
	require.NoError(t, err)
	video := alibabaObject(t, decoded)
	assert.Equal(t, []any{assetID}, video["originTaskIds"])
	assert.Equal(t, []any{previewURL, publicURL}, alibabaObject(t, video["requestBody"])["reference_images"])
	ctx["action"] = video["action"]
	ctx["requestBody"] = video["requestBody"]
	ctx["originTasks"] = []any{map[string]any{"taskId": assetID, "action": "material_upload", "status": "SUCCESS", "data": asset}}
	request, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
	require.NoError(t, err)
	nodes := alibabaObject(t, request)["body"].(map[string]any)["nodeInfoList"].([]any)
	assert.Equal(t, uploadedFile, nodes[4].(map[string]any)["fieldValue"])
	assert.Equal(t, publicURL, nodes[5].(map[string]any)["fieldValue"])
	ctx["apiKey"] = "other-vendor-key"
	_, err = plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
	require.ErrorContains(t, err, "credential changed")
}

func TestRunningHubAcceptsNativeH3Content(t *testing.T) {
	plugin := newRunningHubPlugin(t)
	const image = "https://media.example/uploads/reference.png"

	// H3 native clients send content/duration/ratio and "768P"; both the prompt
	// and reference media must reach the workflow nodes unchanged.
	decoded, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
		"model": "minimax-h3-standard", "body": map[string]any{"kind": "json", "value": map[string]any{
			"model": "minimax-h3-standard",
			"content": []any{
				map[string]any{"type": "text", "text": "<Picture 1> 中的人物在花园散步。"},
				map[string]any{"type": "image_url", "role": "reference_image", "image_url": map[string]any{"url": image}},
			},
			"resolution": "768P", "duration": 14, "ratio": "16:9",
		}},
	})
	require.NoError(t, err)
	request := alibabaObject(t, decoded)["requestBody"].(map[string]any)
	assert.Equal(t, "<Picture 1> 中的人物在花园散步。", request["prompt"])
	assert.Equal(t, float64(14), request["seconds"])
	assert.Equal(t, "480", request["resolution"])
	assert.Equal(t, "16:9", request["aspect_ratio"])
	assert.Equal(t, []any{image}, request["reference_images"])

	value, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
		"baseUrl": "https://www.runninghub.cn", "apiKey": "test-vendor-key", "requestBody": request,
	})
	require.NoError(t, err)
	nodes := alibabaObject(t, value)["body"].(map[string]any)["nodeInfoList"].([]any)
	assert.Equal(t, "0.4", nodes[1].(map[string]any)["fieldValue"])
	assert.Equal(t, "16:9 (Widescreen)", nodes[2].(map[string]any)["fieldValue"])
	assert.Equal(t, "14", nodes[3].(map[string]any)["fieldValue"])
	assert.Equal(t, image, nodes[6].(map[string]any)["fieldValue"])

	usage, err := plugin.Engine.Call(t.Context(), "extractUsage", map[string]any{"requestBody": request})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"seconds": float64(14)}, alibabaObject(t, usage))

	// The flash workflow takes several reference videos from the same array.
	decoded, err = plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
		"model": "minimax-h3-flash", "body": map[string]any{"kind": "json", "value": map[string]any{
			"content": []any{
				map[string]any{"type": "text", "text": "a garden"},
				map[string]any{"type": "video_url", "role": "reference_video", "video_url": map[string]any{"url": "https://media.example/1.mp4"}},
				map[string]any{"type": "video_url", "video_url": map[string]any{"url": "https://media.example/2.mp4"}},
			},
			"duration": 5,
		}},
	})
	require.NoError(t, err)
	request = alibabaObject(t, decoded)["requestBody"].(map[string]any)
	assert.Equal(t, []any{"https://media.example/1.mp4", "https://media.example/2.mp4"}, request["reference_videos"])

	// Mixed encodings and frame roles would silently change the workflow input.
	for _, body := range []map[string]any{
		{"content": []any{map[string]any{"type": "text", "text": "garden"}}, "reference_images": []any{image}},
		{"content": []any{map[string]any{"type": "text", "text": "garden"}}, "prompt": "other"},
		{"content": []any{map[string]any{"type": "text", "text": "garden"}}, "duration": 5, "seconds": 6},
		{"content": []any{map[string]any{"type": "text", "text": "garden"}}, "ratio": "9:16", "aspect_ratio": "16:9"},
		{"content": []any{map[string]any{"type": "image_url", "role": "first_frame", "image_url": map[string]any{"url": image}}}},
		{"content": []any{map[string]any{"type": "text", "text": " "}}},
		{"content": []any{map[string]any{"type": "text", "text": "garden"}}, "resolution": "720P"},
	} {
		_, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
			"model": "minimax-h3-standard", "body": map[string]any{"kind": "json", "value": body},
		})
		require.Error(t, err)
	}
}

func TestRunningHubAcceptsUnifiedVideoAliases(t *testing.T) {
	plugin := newRunningHubPlugin(t)
	const image = "https://media.example/reference.png"
	const video = "https://media.example/reference.mp4"
	const audio = "https://media.example/reference.mp3"
	for _, modelName := range []string{"minimax-h3-standard", "minimax-h3-flash"} {
		t.Run(modelName, func(t *testing.T) {
			body := map[string]any{
				"model": modelName, "prompt": "<Picture 1> walks", "seconds": 11, "duration": 11,
				"size": "480P", "ratio": "16:9", "images": []any{image},
				"metadata": map[string]any{"reference_video": []any{video}, "reference_audio": []any{audio}},
			}
			decoded, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
				"model": modelName, "body": map[string]any{"kind": "json", "value": body},
			})
			require.NoError(t, err)
			request := alibabaObject(t, decoded)["requestBody"].(map[string]any)
			assert.Equal(t, []any{image}, request["reference_images"])
			assert.Equal(t, []any{audio}, request["reference_audio"])
			if modelName == "minimax-h3-standard" {
				assert.Equal(t, "480", request["resolution"])
				assert.Equal(t, video, request["reference_video"])
			} else {
				assert.Equal(t, "480", request["resolution"])
				assert.Equal(t, []any{video}, request["reference_videos"])
			}
			usage, err := plugin.Engine.Call(t.Context(), "extractUsage", map[string]any{"requestBody": request})
			require.NoError(t, err)
			assert.Equal(t, float64(11), alibabaObject(t, usage)["seconds"])
			submit, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
				"baseUrl": "https://www.runninghub.cn", "apiKey": "test-key", "requestBody": request,
			})
			require.NoError(t, err)
			nodes := alibabaObject(t, submit)["body"].(map[string]any)["nodeInfoList"].([]any)
			imageNode, audioNode, videoNode := 6, 12, 15
			if modelName == "minimax-h3-flash" {
				imageNode, audioNode, videoNode = 4, 6, 5
			}
			assert.Equal(t, image, nodes[imageNode].(map[string]any)["fieldValue"])
			assert.Equal(t, audio, nodes[audioNode].(map[string]any)["fieldValue"])
			assert.Equal(t, video, nodes[videoNode].(map[string]any)["fieldValue"])
		})
	}
	for _, extra := range []map[string]any{
		{"images": []any{image}, "reference_images": []any{image}},
		{"size": "768P", "resolution": "768"},
		{"metadata": map[string]any{"reference_video": []any{video, video}}},
		{"metadata": map[string]any{"first_frame_image": image}},
		{"metadata": map[string]any{"unknown": true}},
	} {
		body := map[string]any{"model": "minimax-h3-standard", "prompt": "garden"}
		maps.Copy(body, extra)
		_, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
			"model": "minimax-h3-standard", "body": map[string]any{"kind": "json", "value": body},
		})
		require.Error(t, err)
	}
}

func TestRunningHubH3Workflow(t *testing.T) {
	plugin := newRunningHubPlugin(t)
	images := make([]any, 9)
	videos := make([]any, 3)
	audios := make([]any, 3)
	for i := range images {
		images[i] = "https://media.example/image.png"
	}
	for i := range videos {
		videos[i] = "https://media.example/video.mp4"
		audios[i] = "https://media.example/audio.mp3"
	}
	for _, size := range []string{"480P", "768P"} {
		t.Run(size, func(t *testing.T) {
			input := map[string]any{"model": "h3", "prompt": "garden", "seconds": 11, "size": size, "ratio": "16:9", "images": images,
				"metadata": map[string]any{"reference_video": videos, "reference_audio": audios}}
			decoded, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
				"model": "h3", "body": map[string]any{"kind": "json", "value": input},
			})
			require.NoError(t, err)
			request := alibabaObject(t, decoded)["requestBody"]
			ctx := map[string]any{"model": "h3", "baseUrl": "https://www.runninghub.cn", "apiKey": "test-key", "requestBody": request}
			result, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
			require.NoError(t, err)
			descriptor := alibabaObject(t, result)
			assert.Equal(t, "https://www.runninghub.cn/task/openapi/create", descriptor["url"])
			body := descriptor["body"].(map[string]any)
			assert.Equal(t, "2122337108617953281", body["workflowId"])
			assert.Equal(t, "default", body["instanceType"])
			nodes := body["nodeInfoList"].([]any)
			require.Len(t, nodes, 19)
			assert.Equal(t, float64(864), nodes[1].(map[string]any)["fieldValue"])
			assert.Equal(t, float64(480), nodes[2].(map[string]any)["fieldValue"])
			assert.Equal(t, "https://media.example/image.png", nodes[4].(map[string]any)["fieldValue"])
			assert.Equal(t, "https://media.example/video.mp4", nodes[13].(map[string]any)["fieldValue"])
			assert.Equal(t, "https://media.example/audio.mp3", nodes[16].(map[string]any)["fieldValue"])
			var graph map[string]any
			require.NoError(t, common.UnmarshalJsonStr(body["workflow"].(string), &graph))
			inputs := graph["265"].(map[string]any)["inputs"].(map[string]any)
			assert.Equal(t, []any{"208", float64(0)}, inputs["ref_images.ref_image_8"])
			assert.Equal(t, []any{"225", float64(0)}, inputs["ref_videos.ref_video_2"])
			assert.Equal(t, []any{"242", float64(0)}, inputs["ref_audios.ref_audio_2"])
			usage, err := plugin.Engine.Call(t.Context(), "extractUsage", ctx)
			require.NoError(t, err)
			assert.Equal(t, float64(11), alibabaObject(t, usage)["seconds"])
			parsed, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse", ctx, map[string]any{"body": map[string]any{
				"code": 0, "data": map[string]any{"taskId": "123456", "taskStatus": "QUEUED"},
			}})
			require.NoError(t, err)
			assert.Equal(t, "123456", alibabaObject(t, parsed)["taskId"])
		})
	}
	for _, invalid := range []map[string]any{
		{"images": append(images, images[0])},
		{"metadata": map[string]any{"reference_video": append(videos, videos[0])}},
		{"metadata": map[string]any{"reference_audio": append(audios, audios[0])}},
		{"size": "2K"}, {"seconds": 16},
	} {
		body := map[string]any{"model": "h3", "prompt": "garden"}
		maps.Copy(body, invalid)
		_, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
			"model": "h3", "body": map[string]any{"kind": "json", "value": body},
		})
		require.Error(t, err)
	}
}

func TestRunningHubDomesticMappedWorkflows(t *testing.T) {
	plugin := newRunningHubPlugin(t)
	for _, tc := range []struct {
		model, upstream, workflow string
	}{
		{"h3", "h3-singularity-pika", "2125630182009696258"},
		{"h3-opt", "h3-singularity-pika", "2125630182009696258"},
		{"h3-nsfw", "h3-domestic-nsfw", "2115734062940909570"},
		{"h3-nsfw-opt", "h3-domestic-nsfw", "2115734062940909570"},
	} {
		t.Run(tc.model, func(t *testing.T) {
			decoded, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
				"model": tc.model, "upstreamModel": tc.upstream,
				"body": map[string]any{"kind": "json", "value": map[string]any{
					"model": tc.model, "prompt": "a garden", "seconds": 4, "resolution": "768P", "aspect_ratio": "9:16",
					"reference_images": []any{"https://media.example/image.png"},
					"reference_videos": []any{"https://media.example/video.mp4"},
					"reference_audio":  []any{"https://media.example/audio.mp3"},
				}},
			})
			require.NoError(t, err)
			request := alibabaObject(t, decoded)["requestBody"].(map[string]any)
			assert.Equal(t, tc.model, request["model"], "prompt optimizer needs the client-facing model")
			ctx := map[string]any{"model": tc.model, "upstreamModel": tc.upstream, "baseUrl": "https://www.runninghub.cn", "apiKey": "test-key", "requestBody": request}
			result, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
			require.NoError(t, err)
			body := alibabaObject(t, result)["body"].(map[string]any)
			assert.Equal(t, tc.workflow, body["workflowId"])
			nodes := body["nodeInfoList"].([]any)
			require.Len(t, nodes, 7)
			assert.Equal(t, float64(0.4), nodes[1].(map[string]any)["fieldValue"])
			assert.Equal(t, "9:16 (Portrait Widescreen)", nodes[2].(map[string]any)["fieldValue"])
			assert.Equal(t, "https://media.example/image.png", nodes[4].(map[string]any)["fieldValue"])
			assert.Equal(t, "https://media.example/video.mp4", nodes[5].(map[string]any)["fieldValue"])
			assert.Equal(t, "https://media.example/audio.mp3", nodes[6].(map[string]any)["fieldValue"])
			var graph map[string]any
			require.NoError(t, common.UnmarshalJsonStr(body["workflow"].(string), &graph))
			assert.NotContains(t, graph, "137", "the example image is not a caller reference")
			if tc.upstream == "h3-singularity-pika" {
				assert.Equal(t, "SolAttnPatch", graph["146"].(map[string]any)["class_type"])
				assert.Equal(t, "Minimax-h3_Singularity_ref2va_v1.3_int8.safetensors", graph["156"].(map[string]any)["inputs"].(map[string]any)["unet_name"])
				assert.Equal(t, "pika_h3_flex_ref2va_comfy_bf16.safetensors", graph["153"].(map[string]any)["inputs"].(map[string]any)["lora_name"])
				assert.Equal(t, []any{"158", float64(0)}, graph["125"].(map[string]any)["inputs"].(map[string]any)["sigmas"])
			}
			usage, err := plugin.Engine.Call(t.Context(), "extractUsage", ctx)
			require.NoError(t, err)
			assert.Equal(t, float64(4), alibabaObject(t, usage)["seconds"])
		})
	}
}

func TestRunningHubH3ReferenceImagesReachPromptOptimizer(t *testing.T) {
	plugin := newRunningHubPlugin(t)
	const image = "https://media.example/reference.png"
	for _, tc := range []struct {
		name string
		body map[string]any
	}{
		{"images", map[string]any{"prompt": "garden", "images": []any{image}}},
		{"reference_images", map[string]any{"prompt": "garden", "reference_images": []any{image}}},
		{"native_content", map[string]any{"content": []any{map[string]any{"type": "text", "text": "garden"}, map[string]any{"type": "image_url", "image_url": map[string]any{"url": image}}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			decoded, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
				"model": "h3", "body": map[string]any{"kind": "json", "value": tc.body},
			})
			require.NoError(t, err)
			request := alibabaObject(t, decoded)["requestBody"].(map[string]any)
			var received map[string]any
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				require.NoError(t, common.DecodeJson(r.Body, &received))
				_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"optimized"}}]}`))
			}))
			defer upstream.Close()
			optimizer := kitdto.TaskPromptOptimizer{BaseURL: upstream.URL, APIKey: "test", Model: "vision"}
			require.NoError(t, service.OptimizeTaskPrompt(t.Context(), optimizer, "", request))
			messages := received["messages"].([]any)
			parts := messages[1].(map[string]any)["content"].([]any)
			require.Len(t, parts, 3)
			assert.Equal(t, image, parts[2].(map[string]any)["image_url"].(map[string]any)["url"])
			assert.Equal(t, "optimized", request["prompt"])
		})
	}
}

func TestRunningHubNSFWWorkflow(t *testing.T) {
	plugin := newRunningHubPlugin(t)
	assert.Contains(t, plugin.Meta.Models, "h3-nsfw")
	input := map[string]any{
		"model": "h3-nsfw", "prompt": "garden", "seconds": 7, "resolution": "480", "aspect_ratio": "16:9",
		"reference_images": []any{"https://media.example/image.png"},
		"reference_videos": []any{"https://media.example/video.mp4"},
		"reference_audio":  []any{"https://media.example/audio.mp3"},
	}
	decoded, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
		"model": "h3-nsfw", "body": map[string]any{"kind": "json", "value": input},
	})
	require.NoError(t, err)
	ctx := map[string]any{"model": "h3-nsfw", "baseUrl": "https://www.runninghub.cn", "apiKey": "key", "requestBody": alibabaObject(t, decoded)["requestBody"]}
	value, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
	require.NoError(t, err)
	body := alibabaObject(t, value)["body"].(map[string]any)
	assert.Equal(t, "2122320220512944129", body["workflowId"])
	assert.Equal(t, "default", body["instanceType"])
	nodes := body["nodeInfoList"].([]any)
	require.Len(t, nodes, 7)
	assert.Equal(t, "garden", nodes[0].(map[string]any)["fieldValue"])
	assert.Equal(t, float64(7), nodes[3].(map[string]any)["fieldValue"])
	assert.Equal(t, "https://media.example/image.png", nodes[4].(map[string]any)["fieldValue"])
	assert.Equal(t, "https://media.example/video.mp4", nodes[5].(map[string]any)["fieldValue"])
	assert.Equal(t, "https://media.example/audio.mp3", nodes[6].(map[string]any)["fieldValue"])
	var graph map[string]any
	require.NoError(t, common.UnmarshalJsonStr(body["workflow"].(string), &graph))
	assert.Equal(t, "singularityV2X10eros_prism.safetensors", graph["127"].(map[string]any)["inputs"].(map[string]any)["unet_name"])
	assert.Equal(t, "MysticXXX_MMH3-V5-ref2va.safetensors", graph["150"].(map[string]any)["inputs"].(map[string]any)["lora_name"])
	assert.NotContains(t, graph, "149")
	assert.Equal(t, float64(24), graph["130"].(map[string]any)["inputs"].(map[string]any)["fps"])
	assert.Equal(t, []any{"122", float64(0)}, graph["130"].(map[string]any)["inputs"].(map[string]any)["images"])
	assert.Equal(t, []any{"124", float64(0)}, graph["125"].(map[string]any)["inputs"].(map[string]any)["sigmas"])
	assert.NotContains(t, graph, "137", "the exported example image must not be submitted")
	usage, err := plugin.Engine.Call(t.Context(), "extractUsage", ctx)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"seconds": float64(7)}, alibabaObject(t, usage))
	for _, model := range []string{"h3", "h3-nsfw", "minimax-h3-flash", "minimax-h3-flash-optimized"} {
		for _, field := range []string{"resolution", "size"} {
			for _, resolution := range []string{"1080P", "2K"} {
				request := map[string]any{"model": model, "prompt": "garden", field: resolution}
				_, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
					"model": model, "body": map[string]any{"kind": "json", "value": request},
				})
				require.Error(t, err)
				_, err = plugin.Engine.Call(t.Context(), "extractUsage", map[string]any{"model": model, "requestBody": request})
				require.Error(t, err)
			}
		}
	}
	input["resolution"] = "768P"
	value, err = plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{"model": "h3-nsfw", "baseUrl": "https://www.runninghub.ai", "apiKey": "key", "requestBody": input})
	require.NoError(t, err)
	body = alibabaObject(t, value)["body"].(map[string]any)
	assert.Equal(t, "default", body["instanceType"])
	assert.Equal(t, float64(0.4), body["nodeInfoList"].([]any)[1].(map[string]any)["fieldValue"])
}

func TestRunningHubPromptOptimizedVariantsShareBaseWorkflows(t *testing.T) {
	plugin := newRunningHubPlugin(t)
	for _, tc := range []struct{ base, optimized, workflow, url string }{
		{"minimax-h3-standard", "minimax-h3-optimized", "2110357037929558018", "https://www.runninghub.cn/openapi/v2/run/ai-app/2110357037929558018"},
		{"minimax-h3-flash", "minimax-h3-flash-optimized", "2121984535545368578", "https://www.runninghub.cn/task/openapi/create"},
		{"h3", "h3-opt", "2122337108617953281", "https://www.runninghub.cn/task/openapi/create"},
		{"h3-nsfw", "h3-nsfw-opt", "2122320220512944129", "https://www.runninghub.cn/task/openapi/create"},
		{"h3-pika", "h3-pika-opt", "2115734062940909570", "https://www.runninghub.cn/task/openapi/create"},
	} {
		t.Run(tc.optimized, func(t *testing.T) {
			optimizer := kitdto.TaskPromptOptimizer{Enabled: true, Models: []string{tc.optimized}}
			assert.True(t, optimizer.AppliesTo(tc.optimized))
			assert.False(t, optimizer.AppliesTo(tc.base), "the plain variant keeps the caller's prompt")
			var descriptors []map[string]any
			for _, modelName := range []string{tc.base, tc.optimized} {
				assert.Contains(t, plugin.Meta.Models, modelName)
				decoded, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
					"model": modelName, "body": map[string]any{"kind": "json", "value": map[string]any{
						"model": modelName, "prompt": "a garden", "seconds": 4, "resolution": "480", "aspect_ratio": "9:16",
						"reference_images": []any{"https://media.example/a.jpg"}, "reference_video": "https://media.example/a.mp4",
					}},
				})
				require.NoError(t, err)
				intent := alibabaObject(t, decoded)
				assert.Equal(t, modelName, intent["model"])
				ctx := map[string]any{
					"model": modelName, "baseUrl": "https://www.runninghub.cn", "apiKey": "test-vendor-key",
					"requestBody": intent["requestBody"],
				}
				if modelName == "h3-pika-opt" {
					request := intent["requestBody"].(map[string]any)
					assert.Equal(t, "h3-opt", request["model"])
					_, err = plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
					require.ErrorContains(t, err, "Prompt optimization failed")
					request["runninghub_original_prompt"] = "the prompt before optimization"
				}
				value, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
				require.NoError(t, err)
				descriptor := alibabaObject(t, value)
				assert.Equal(t, tc.url, descriptor["url"])
				descriptors = append(descriptors, descriptor)
				usage, err := plugin.Engine.Call(t.Context(), "extractUsage", ctx)
				require.NoError(t, err)
				assert.Equal(t, map[string]any{"seconds": float64(4)}, alibabaObject(t, usage))
			}
			if tc.base == "minimax-h3-flash" || tc.base == "h3" || tc.base == "h3-nsfw" || tc.base == "h3-pika" {
				for _, descriptor := range descriptors {
					body := descriptor["body"].(map[string]any)
					var graph map[string]any
					require.NoError(t, common.UnmarshalJsonStr(body["workflow"].(string), &graph))
					seedNode := "256"
					if tc.base == "h3-nsfw" {
						seedNode = "129"
					}
					delete(graph[seedNode].(map[string]any)["inputs"].(map[string]any), "noise_seed")
					encoded, err := common.Marshal(graph)
					require.NoError(t, err)
					body["workflow"] = string(encoded)
				}
			}
			assert.Equal(t, descriptors[0], descriptors[1], "optimized variants must preserve every upstream field")
		})
	}
}

func TestRunningHubCancelTask(t *testing.T) {
	plugin := newRunningHubPlugin(t)
	ctx := map[string]any{"taskId": "2118788817883451393", "publicTaskId": "task_public", "action": "video_generation", "model": "minimax-h3-flash", "upstreamModel": "minimax-h3-flash", "baseUrl": "https://www.runninghub.cn", "apiKey": "test-key", "data": nil, "state": nil}

	value, err := plugin.Engine.Call(t.Context(), "buildCancelRequest", ctx)
	require.NoError(t, err)
	descriptor := alibabaObject(t, value)
	assert.Equal(t, "https://www.runninghub.cn/task/openapi/cancel", descriptor["url"])
	assert.Equal(t, "POST", descriptor["method"])
	assert.Equal(t, map[string]any{"apiKey": "test-key", "taskId": "2118788817883451393"}, descriptor["body"])
	assert.NotContains(t, descriptor["headers"].(map[string]any), "Authorization", "the v1 cancel envelope carries the key in the body")

	parsed, err := plugin.Engine.Call(t.Context(), "parseCancelResponse", ctx, map[string]any{"code": 0, "msg": "success"})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"action": "cancel", "status": "cancelled"}, alibabaObject(t, parsed))

	for _, tc := range []struct {
		name    string
		body    map[string]any
		message string
	}{
		{"already finished", map[string]any{"code": 817, "msg": "APIKEY_TASK_CANCEL_NOT_ALLOWED"}, "upstream task already finished"},
		{"unknown task", map[string]any{"code": 807, "msg": "APIKEY_TASK_NOT_FOUND"}, "upstream task not found"},
		{"vendor failure", map[string]any{"code": 1000, "msg": "vendor diagnostics"}, "Video task cancellation failed: vendor diagnostics"},
		{"not an object", nil, "unrecognized response"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := plugin.Engine.Call(t.Context(), "parseCancelResponse", ctx, tc.body)
			require.ErrorContains(t, err, tc.message)
		})
	}
	_, err = plugin.Engine.Call(t.Context(), "buildCancelRequest", map[string]any{"taskId": "not-numeric", "baseUrl": "https://www.runninghub.cn", "apiKey": "k"})
	require.ErrorContains(t, err, "Invalid video taskId")
}

func TestRunningHubFlashWorkflow(t *testing.T) {
	plugin := newRunningHubPlugin(t)
	assert.Contains(t, plugin.Meta.Models, "minimax-h3-standard")
	assert.Contains(t, plugin.Meta.Models, "minimax-h3-optimized")
	assert.Contains(t, plugin.Meta.Models, "minimax-h3-flash")
	body := map[string]any{
		"model": "minimax-h3-flash", "prompt": strings.Repeat("猫🐈", 3000), "seconds": 13,
		"reference_images": []any{"https://media.example/1.png", "https://media.example/2.png", "https://media.example/3.png", "https://media.example/4.png", "https://media.example/5.png", "https://media.example/6.png", "https://media.example/7.png", "https://media.example/8.png", "https://media.example/9.png"},
		"reference_audio":  []any{"https://media.example/1.flac", "https://media.example/2.flac", "https://media.example/3.flac"},
		"reference_videos": []any{"https://media.example/1.mp4", "https://media.example/2.mp4", "https://media.example/3.mp4"},
	}
	decoded, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
		"model": "minimax-h3-flash", "body": map[string]any{"kind": "json", "value": body},
	})
	require.NoError(t, err)
	ctx := map[string]any{"model": "minimax-h3-flash", "baseUrl": "https://www.runninghub.cn", "apiKey": "test-key", "requestBody": alibabaObject(t, decoded)["requestBody"]}
	value, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
	require.NoError(t, err)
	descriptor := alibabaObject(t, value)
	assert.Equal(t, "https://www.runninghub.cn/task/openapi/create", descriptor["url"])
	upstream := descriptor["body"].(map[string]any)
	assert.Equal(t, "2121984535545368578", upstream["workflowId"])
	assert.Equal(t, "test-key", upstream["apiKey"])
	assert.Equal(t, "default", upstream["instanceType"])
	assert.NotContains(t, upstream, "webappId")
	assert.NotContains(t, upstream, "usePersonalQueue")
	nodes := upstream["nodeInfoList"].([]any)
	require.Len(t, nodes, 19)
	assert.Equal(t, map[string]any{"nodeId": "265", "fieldName": "prompt", "fieldValue": body["prompt"]}, nodes[0])
	assert.Equal(t, float64(480), nodes[1].(map[string]any)["fieldValue"])
	assert.Equal(t, float64(864), nodes[2].(map[string]any)["fieldValue"])
	assert.Equal(t, map[string]any{"nodeId": "265", "fieldName": "length", "fieldValue": float64(328)}, nodes[3])
	assert.Equal(t, map[string]any{"nodeId": "208", "fieldName": "image", "fieldValue": "https://media.example/9.png"}, nodes[12])
	assert.Equal(t, map[string]any{"nodeId": "224", "fieldName": "file", "fieldValue": "https://media.example/3.mp4"}, nodes[15])
	assert.Equal(t, map[string]any{"nodeId": "242", "fieldName": "audio", "fieldValue": "https://media.example/3.flac"}, nodes[18])
	var graph map[string]any
	require.NoError(t, common.UnmarshalJsonStr(upstream["workflow"].(string), &graph))
	assert.Equal(t, "Cobijada_H3_Hybrid_Uncensored_pruned_hybrid_int8_convrot_pruned.safetensors", graph["9313"].(map[string]any)["inputs"].(map[string]any)["unet_name"])
	assert.Equal(t, "MysticXXX_MMH3-V5.1.safetensors", graph["9312"].(map[string]any)["inputs"].(map[string]any)["lora_name"])
	assert.Equal(t, "pika_h3_flex_ref2va_comfy_bf16.safetensors", graph["9310"].(map[string]any)["inputs"].(map[string]any)["lora_name"])
	assert.Equal(t, "VHS_VideoCombine", graph["264"].(map[string]any)["class_type"])
	flash265 := graph["265"].(map[string]any)["inputs"].(map[string]any)
	assert.Equal(t, []any{"208", float64(0)}, flash265["ref_images.ref_image_8"])
	assert.Equal(t, []any{"225", float64(0)}, flash265["ref_videos.ref_video_2"])
	assert.Equal(t, []any{"242", float64(0)}, flash265["ref_audios.ref_audio_2"])
	parsed, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse", ctx, map[string]any{"body": map[string]any{
		"code": 0, "data": map[string]any{"taskId": "2013508786110730241", "taskStatus": "RUNNING"},
	}})
	require.NoError(t, err)
	assert.Equal(t, "2013508786110730241", alibabaObject(t, parsed)["taskId"])
	assert.Equal(t, map[string]any{"seconds": float64(13)}, alibabaObject(t, parsed)["state"])
	usage, err := plugin.Engine.Call(t.Context(), "extractUsageOnComplete", map[string]any{
		"model": "minimax-h3-flash", "state": map[string]any{"seconds": 13},
	}, map[string]any{"status": "SUCCESS", "usage": map[string]any{"taskCostTime": 900}})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"seconds": float64(13)}, alibabaObject(t, usage))
	for _, response := range []map[string]any{
		{"code": 1007},
		{"code": 0, "data": map[string]any{"taskId": ""}},
		{"code": 0, "data": map[string]any{"taskId": float64(2013508786110730241)}},
	} {
		_, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse", ctx, map[string]any{"body": response})
		require.Error(t, err)
	}
	for _, tc := range []struct {
		field string
		value any
	}{
		{"upscale", 1}, {"nodeInfoList", []any{}}, {"retainSeconds", 30}, {"webhookUrl", "https://example.com"},
		{"seconds", 3}, {"seconds", 16}, {"seconds", relaycommon.MaxTaskDurationSeconds + 1}, {"seconds", -1}, {"seconds", 4.5},
		{"megapixels", 1.1}, {"use_personal_queue", false}, {"use_personal_queue", true}, {"use_personal_queue", nil}, {"instance_type", "default"}, {"instance_type", "plus"},
		{"reference_images", []any{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"}},
		{"reference_videos", []any{"1", "2", "3", "4"}},
	} {
		request := map[string]any{"model": "minimax-h3-flash", "prompt": "garden", tc.field: tc.value}
		_, err := plugin.Engine.Call(t.Context(), "extractUsage", map[string]any{"requestBody": request})
		require.Error(t, err, tc.field)
	}
	for _, seconds := range []int{4, 15} {
		_, err := plugin.Engine.Call(t.Context(), "extractUsage", map[string]any{"requestBody": map[string]any{"model": "minimax-h3-flash", "prompt": "garden", "seconds": seconds}})
		require.NoError(t, err)
	}
	value, err = plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{"baseUrl": "https://www.runninghub.cn", "apiKey": "test-key", "requestBody": map[string]any{"model": "minimax-h3-flash", "prompt": "garden"}})
	require.NoError(t, err)
	for _, node := range alibabaObject(t, value)["body"].(map[string]any)["nodeInfoList"].([]any)[4:] {
		assert.Equal(t, "None", node.(map[string]any)["fieldValue"], "do not inherit workflow sample media")
	}
	decoded, err = plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{"model": "minimax-h3-flash", "body": map[string]any{"kind": "json", "value": map[string]any{
		"prompt": "garden", "reference_video": "https://media.example/legacy.mp4",
	}}})
	require.NoError(t, err)
	value, err = plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{"baseUrl": "https://www.runninghub.cn", "apiKey": "test-key", "requestBody": alibabaObject(t, decoded)["requestBody"]})
	require.NoError(t, err, "repeated normalization must preserve single-video compatibility")
	nodes = alibabaObject(t, value)["body"].(map[string]any)["nodeInfoList"].([]any)
	assert.Equal(t, "https://media.example/legacy.mp4", nodes[4].(map[string]any)["fieldValue"])
}
