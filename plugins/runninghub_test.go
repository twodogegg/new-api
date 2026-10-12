package plugins_test

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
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
	"github.com/gin-gonic/gin"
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
	allowed, _ := model.ChannelSatisfiesFilters(channel, "minimax-h3", filters)
	require.True(t, allowed, "the video path must admit its bound task plugin")
	channel.SetSetting(kitdto.ChannelSettings{TaskPluginKey: "different-provider"})
	allowed, _ = model.ChannelSatisfiesFilters(channel, "minimax-h3", filters)
	assert.False(t, allowed, "the path exemption must not admit another provider")
	filters[0].TaskPluginKey = ""
	allowed, _ = model.ChannelSatisfiesFilters(channel, "minimax-h3", filters)
	assert.False(t, allowed, "unclaimed video requests must still use a unified-video channel")
	decoded, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
		"model": "client-alias", "upstreamModel": "minimax-h3",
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
	assert.Equal(t, "1.5", nodes[4].(map[string]any)["fieldValue"])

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

	// Preserve long UTF-16 input and normalize both resolution presets repeatedly.
	prompt := strings.Repeat("猫🐈", 3000)
	for _, modelName := range []string{"minimax-h3", "minimax-h3-flash"} {
		for _, tc := range []struct{ resolution, standardMP, flashMP string }{{"480", "0.17", "0.4"}, {"768", "0.45", "1"}} {
			for _, ratio := range []string{"16:9", "9:16"} {
				decoded, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
					"model": modelName, "body": map[string]any{"kind": "json", "value": map[string]any{"prompt": prompt, "resolution": tc.resolution, "aspect_ratio": ratio}},
				})
				require.NoError(t, err)
				value, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{"baseUrl": "https://www.runninghub.cn", "apiKey": "test-vendor-key", "requestBody": alibabaObject(t, decoded)["requestBody"]})
				require.NoError(t, err)
				nodes := alibabaObject(t, value)["body"].(map[string]any)["nodeInfoList"].([]any)
				assert.Equal(t, prompt, nodes[0].(map[string]any)["fieldValue"])
				expectedMP := tc.standardMP
				if modelName == "minimax-h3-flash" {
					expectedMP = tc.flashMP
				} else {
					assert.Equal(t, "1.5", nodes[4].(map[string]any)["fieldValue"])
				}
				assert.Equal(t, expectedMP, nodes[1].(map[string]any)["fieldValue"])
			}
		}
	}
}

func TestRunningHubRejectsInvalidInputBeforeSubmission(t *testing.T) {
	plugin := newRunningHubPlugin(t)
	for _, tc := range []struct {
		name   string
		fields map[string]any
		files  []any
	}{
		{"missing model", map[string]any{}, []any{map[string]any{"field": "file", "size": 1}}},
		{"different model", map[string]any{"model": []any{"other"}}, []any{map[string]any{"field": "file", "size": 1}}},
		{"client upload credential", map[string]any{"model": []any{"minimax-h3"}, "apiKey": []any{"other-key"}}, []any{}},
		{"missing upload", map[string]any{"model": []any{"minimax-h3"}}, []any{}},
		{"empty upload", map[string]any{"model": []any{"minimax-h3"}}, []any{map[string]any{"field": "file", "size": 0}}},
		{"wrong upload field", map[string]any{"model": []any{"minimax-h3"}}, []any{map[string]any{"field": "image", "size": 1}}},
		{"non-media upload", map[string]any{"model": []any{"minimax-h3"}}, []any{map[string]any{"field": "file", "size": 1, "filename": "notes.txt", "mimeType": "text/plain"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := plugin.Engine.CallMember(t.Context(), "native", "upload", map[string]any{"body": map[string]any{
				"kind": "multipart", "fields": tc.fields, "files": tc.files,
			}})
			require.Error(t, err)
		})
	}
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
		{"resolution unsupported", "resolution", "720"},
		{"resolution numeric", "resolution", 480},
		{"raw megapixels", "megapixels", 0.17},
		{"resolution too large", "megapixels", 1.1},
		{"upscale too large", "upscale", 3},
		{"unknown aspect ratio", "aspect_ratio", "adaptive"},
		{"square aspect ratio", "aspect_ratio", "1:1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := map[string]any{"model": "minimax-h3", "prompt": "a garden", tc.field: tc.value}
			_, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
				"model": "minimax-h3", "body": map[string]any{"kind": "json", "value": body},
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
}

func TestRunningHubPollingAndPerSecondSettlement(t *testing.T) {
	plugin := newRunningHubPlugin(t)
	const expression = `tier("base", u("seconds") * 0.06)`
	schema, _ := plugin.Meta.UsageForModel("minimax-h3")
	require.NoError(t, billing_setting.SmokeTestTaskExpr(expression, schema))
	adaptor := taskplugin.New(plugin)
	adaptor.Init(&relaycommon.RelayInfo{
		ChannelMeta:     &relaycommon.ChannelMeta{ChannelBaseUrl: "https://www.runninghub.cn", ApiKey: "test-vendor-key", UpstreamModelName: "minimax-h3"},
		OriginModelName: "minimax-h3",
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
				Properties:  model.Properties{OriginModelName: "minimax-h3", UpstreamModelName: "minimax-h3"},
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

func TestRunningHubMediaUploadsAndReferences(t *testing.T) {
	plugin := newRunningHubPlugin(t)
	assert.Equal(t, "/v1/h3-video-assets", plugin.Meta.Routes[0].Path)
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	require.NoError(t, writer.WriteField("model", "minimax-h3"))
	part, err := writer.CreateFormFile("file", "reference.png")
	require.NoError(t, err)
	_, err = part.Write([]byte("reference-file-bytes"))
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/h3-video-assets", &body)
	c.Request.Header.Set("Content-Type", writer.FormDataContentType())
	t.Cleanup(func() { common.CleanupBodyStorage(c) })
	decoded, err := plugin.Engine.CallMember(t.Context(), "native", "upload", map[string]any{"body": map[string]any{
		"kind": "multipart", "fields": map[string]any{"model": []any{"minimax-h3"}},
		"files": []any{map[string]any{"ref": "request_file:file", "field": "file", "filename": "reference.png", "mimeType": "application/octet-stream", "size": 20}},
	}})
	require.NoError(t, err)
	intent := alibabaObject(t, decoded)
	assert.Equal(t, "material_upload", intent["action"])
	c.Set("task_request", intent["requestBody"])
	info := &relaycommon.RelayInfo{
		ChannelMeta:   &relaycommon.ChannelMeta{ChannelBaseUrl: "https://www.runninghub.cn", ApiKey: "test-vendor-key"},
		TaskRelayInfo: &relaycommon.TaskRelayInfo{Action: "material_upload", PublicTaskID: "task_image"},
	}
	adaptor := taskplugin.New(plugin)
	adaptor.Init(info)
	upstreamBody, err := adaptor.BuildRequestBody(c, info)
	require.NoError(t, err)
	request, err := http.NewRequest(http.MethodPost, "https://www.runninghub.cn/task/openapi/upload", upstreamBody)
	require.NoError(t, err)
	require.NoError(t, adaptor.BuildRequestHeader(c, request, info))
	assert.Empty(t, request.Header.Get("Authorization"))
	_, parameters, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	require.NoError(t, err)
	form, err := multipart.NewReader(upstreamBody, parameters["boundary"]).ReadForm(1 << 20)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, form.RemoveAll()) })
	assert.Equal(t, []string{"test-vendor-key"}, form.Value["apiKey"])
	assert.Equal(t, []string{"input"}, form.Value["fileType"])
	assert.NotContains(t, form.Value, "model")
	require.Len(t, form.File["file"], 1)
	file, err := form.File["file"][0].Open()
	require.NoError(t, err)
	content, err := io.ReadAll(file)
	require.NoError(t, err)
	require.NoError(t, file.Close())
	assert.Equal(t, "reference-file-bytes", string(content))
	parsed, taskErr := adaptor.ParseResponse(c, &http.Response{
		StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"code":0,"data":{"fileName":"api/reference.png"}}`)),
	}, info)
	require.Nil(t, taskErr)
	require.NotNil(t, parsed.Immediate)
	assert.Equal(t, "SUCCESS", parsed.Immediate.Status)
	assert.Equal(t, map[string]any{"seconds": float64(0)}, parsed.Immediate.UsageFacts)
	var data map[string]any
	require.NoError(t, common.Unmarshal(parsed.TaskData, &data))
	presented, err := plugin.Engine.CallMember(t.Context(), "native", "uploaded", map[string]any{}, map[string]any{"task_id": "task_image", "data": data})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"id": "task_image", "object": "video.asset", "filename": "reference.png", "media_type": "image"}, alibabaObject(t, presented))
	assert.NotContains(t, alibabaObject(t, presented), "credentialTag")
	usage, err := adaptor.ExtractUsageFactsValidated(c, info)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"seconds": float64(0)}, usage)
	settlement, _, err := service.EvaluateTaskCompletionUsage(&billingexpr.BillingSnapshot{
		ExprString: `tier("base", u("seconds") * 0.06)`, GroupRatio: 1, QuotaPerUnit: 500000, TaskUsageBilling: true,
		UsageFacts: usage,
	}, parsed.Immediate.UsageFacts)
	require.NoError(t, err)
	assert.Zero(t, settlement.ActualQuotaAfterGroup)
	for _, upstream := range []string{`{"code":1007}`, `{"code":0,"data":{}}`, `{"code":0,"data":{"fileName":"https://example.com/file"}}`} {
		_, taskErr := adaptor.ParseResponse(c, &http.Response{
			StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(upstream)),
		}, info)
		require.NotNil(t, taskErr, "failed uploads must not return a usable reference")
	}
	for _, tc := range []struct {
		filename string
		wantType string
	}{{"reference.mp3", "audio"}, {"reference.mp4", "video"}} {
		decoded, err := plugin.Engine.CallMember(t.Context(), "native", "upload", map[string]any{"body": map[string]any{
			"kind": "multipart", "fields": map[string]any{"model": []any{"minimax-h3"}},
			"files": []any{map[string]any{"ref": "request_file:file", "field": "file", "filename": tc.filename, "mimeType": "application/octet-stream", "size": 20}},
		}})
		require.NoError(t, err)
		assert.Equal(t, tc.wantType, alibabaObject(t, decoded)["requestBody"].(map[string]any)["mediaType"])
	}

	decoded, err = plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
		"model": "minimax-h3", "body": map[string]any{"kind": "json", "value": map[string]any{
			"prompt": "<Picture 1> in a garden", "seconds": 4, "reference_images": []any{"task_image"},
		}},
	})
	require.NoError(t, err)
	intent = alibabaObject(t, decoded)
	assert.Equal(t, []any{"task_image"}, intent["originTaskIds"])
	ctx := map[string]any{
		"baseUrl": "https://www.runninghub.cn", "apiKey": "test-vendor-key", "requestBody": intent["requestBody"],
		"originTasks": []any{map[string]any{"taskId": "task_image", "action": "material_upload", "status": "SUCCESS", "data": data}},
	}
	value, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
	require.NoError(t, err)
	nodes := alibabaObject(t, value)["body"].(map[string]any)["nodeInfoList"].([]any)
	assert.Equal(t, "api/reference.png", nodes[5].(map[string]any)["fieldValue"])
	ctx["apiKey"] = "another-account-key"
	_, err = plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
	require.Error(t, err, "credential rotation or multi-key selection must not forward a different account's file")
	ctx["apiKey"] = "test-vendor-key"
	ctx["originTasks"] = []any{}
	_, err = plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
	require.Error(t, err, "references must be resolved by the host")
	ctx["originTasks"] = []any{map[string]any{"taskId": "task_image", "action": "material_upload", "status": "SUCCESS", "data": map[string]any{"mediaType": "audio"}}}
	_, err = plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
	require.Error(t, err, "wrong media types must be rejected before generation")
}

func TestRunningHubFlashWorkflow(t *testing.T) {
	plugin := newRunningHubPlugin(t)
	assert.Contains(t, plugin.Meta.Models, "minimax-h3")
	assert.Contains(t, plugin.Meta.Models, "minimax-h3-flash")
	body := map[string]any{
		"model": "minimax-h3-flash", "prompt": strings.Repeat("猫🐈", 3000), "seconds": 13,
		"reference_images": []any{"1.png", "2.png", "3.png", "4.png", "5.png", "6.png", "7.png", "8.png", "9.png"},
		"reference_audio":  []any{"1.flac", "2.flac", "3.flac"},
		"reference_videos": []any{"1.mp4", "2.mp4", "3.mp4"},
	}
	decoded, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
		"model": "minimax-h3-flash", "body": map[string]any{"kind": "json", "value": body},
	})
	require.NoError(t, err)
	ctx := map[string]any{"model": "minimax-h3-flash", "baseUrl": "https://www.runninghub.cn", "apiKey": "test-key", "requestBody": alibabaObject(t, decoded)["requestBody"]}
	value, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
	require.NoError(t, err)
	descriptor := alibabaObject(t, value)
	assert.Equal(t, "https://www.runninghub.cn/openapi/v2/run/ai-app/2108950814713798657", descriptor["url"])
	assert.Equal(t, "Bearer test-key", descriptor["headers"].(map[string]any)["Authorization"])
	upstream := descriptor["body"].(map[string]any)
	assert.NotContains(t, upstream, "apiKey")
	assert.NotContains(t, upstream, "webappId")
	assert.Equal(t, "default", upstream["instanceType"])
	assert.Equal(t, false, upstream["usePersonalQueue"])
	nodes := upstream["nodeInfoList"].([]any)
	require.Len(t, nodes, 19)
	assert.Equal(t, map[string]any{"nodeId": "138", "fieldName": "value", "fieldValue": body["prompt"]}, nodes[0])
	assert.Equal(t, "1", nodes[1].(map[string]any)["fieldValue"])
	assert.Equal(t, "9:16 (Portrait Widescreen)", nodes[2].(map[string]any)["fieldValue"])
	assert.Equal(t, map[string]any{"nodeId": "132", "fieldName": "value", "fieldValue": "13"}, nodes[3])
	assert.Equal(t, map[string]any{"nodeId": "187", "fieldName": "image", "fieldValue": "9.png"}, nodes[12])
	assert.Equal(t, map[string]any{"nodeId": "183", "fieldName": "audio", "fieldValue": "3.flac"}, nodes[15])
	assert.Equal(t, map[string]any{"nodeId": "185", "fieldName": "video", "fieldValue": "3.mp4"}, nodes[18])
	parsed, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse", ctx, map[string]any{"body": map[string]any{
		"taskId": "2013508786110730241", "status": "RUNNING", "errorCode": "",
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
		{"taskId": "2013508786110730241", "status": "FAILED", "errorCode": "1000"},
		{"code": 1007}, {"taskId": ""}, {"taskId": float64(2013508786110730241)},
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
		{"megapixels", 1.1}, {"use_personal_queue", "false"}, {"instance_type", "unknown"},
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
		"prompt": "garden", "reference_videos": []any{"task_video_1", "task_video_2", "task_video_3"},
	}}})
	require.NoError(t, err)
	assert.Equal(t, []any{"task_video_1", "task_video_2", "task_video_3"}, alibabaObject(t, decoded)["originTaskIds"])
	decoded, err = plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{"model": "minimax-h3-flash", "body": map[string]any{"kind": "json", "value": map[string]any{
		"prompt": "garden", "reference_video": "legacy.mp4",
	}}})
	require.NoError(t, err)
	value, err = plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{"baseUrl": "https://www.runninghub.cn", "apiKey": "test-key", "requestBody": alibabaObject(t, decoded)["requestBody"]})
	require.NoError(t, err, "repeated normalization must preserve single-video compatibility")
	nodes = alibabaObject(t, value)["body"].(map[string]any)["nodeInfoList"].([]any)
	assert.Equal(t, "legacy.mp4", nodes[16].(map[string]any)["fieldValue"])
}

func TestRunningHubModelIdentity(t *testing.T) {
	registry := jsplugin.NewRegistry()
	_, err := registry.Register(`export const meta = {apiVersion:1,key:"hailuo",name:"MiniMax",version:"1.0.0",author:{name:"new-api"},models:["MiniMax-H3"]};`, jsplugin.Options{})
	require.NoError(t, err)
	source, err := os.ReadFile("custom/runninghub-h3/plugin.js")
	require.NoError(t, err)
	plugin, err := registry.Register(string(source), jsplugin.Options{})
	require.NoError(t, err)
	generation := registry.Generation()
	for _, name := range []string{"minimax-h3", "MiniMax-H3"} {
		canonical, ok := generation.CanonicalModel(name)
		require.True(t, ok)
		assert.Equal(t, name, canonical)
	}
	_, ok := generation.CanonicalModel("MINIMAX-H3")
	assert.False(t, ok, "ambiguous casing must not select another model or its pricing")
	selected, ok := generation.GetByModel("minimax-h3")
	require.True(t, ok)
	assert.Same(t, plugin, selected)
	assert.NotContains(t, plugin.Meta.Models, "runninghub-minimax-h3")
}
