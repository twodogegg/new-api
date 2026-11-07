package plugins_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	taskplugin "github.com/QuantumNous/new-api/relay/channel/task/jsplugin"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newWiroPlugin(t *testing.T) *jsplugin.LoadedPlugin {
	t.Helper()
	source, err := os.ReadFile("custom/wiro/plugin.js")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().Register(string(source), jsplugin.Options{Key: "wiro"})
	require.NoError(t, err)
	return plugin
}

func TestWiroCredentialHeaders(t *testing.T) {
	plugin := newWiroPlugin(t)
	for _, hook := range []string{"buildSubmitRequest", "buildQueryRequest"} {
		t.Run(hook, func(t *testing.T) {
			ctx := map[string]any{
				"model": "Qwen-Image-2.1", "taskId": "2221", "baseUrl": "https://api.wiro.ai", "apiKey": "example-key|example-secret",
				"requestBody": map[string]any{"parameters": map[string]any{"prompt": "a garden", "samples": 1}, "images": []any{}},
			}
			var previousNonce any
			for range 2 {
				value, err := plugin.Engine.Call(t.Context(), hook, ctx)
				require.NoError(t, err)
				descriptor := alibabaObject(t, value)
				headers := descriptor["headers"].(map[string]any)
				assert.Equal(t, "example-key", headers["x-api-key"])
				nonce := headers["x-nonce"].(string)
				assert.Regexp(t, `^[0-9]+$`, nonce)
				assert.NotEqual(t, previousNonce, nonce)
				previousNonce = nonce
				mac := hmac.New(sha256.New, []byte("example-key"))
				_, err = mac.Write([]byte("example-secret" + nonce))
				require.NoError(t, err)
				assert.Equal(t, hex.EncodeToString(mac.Sum(nil)), headers["x-signature"])
				encoded, err := common.Marshal(descriptor)
				require.NoError(t, err)
				assert.NotContains(t, string(encoded), "example-secret")
				assert.NotContains(t, headers, "Authorization")
			}
			ctx["apiKey"] = "example-key"
			value, err := plugin.Engine.Call(t.Context(), hook, ctx)
			require.NoError(t, err)
			headers := alibabaObject(t, value)["headers"].(map[string]any)
			assert.Equal(t, "example-key", headers["x-api-key"])
			assert.NotContains(t, headers, "x-signature")
			assert.NotContains(t, headers, "x-nonce")
			for _, credentials := range []string{"", "|example-secret", "example-key|", "example-key|example-secret|extra", "example-key\nInjected"} {
				ctx["apiKey"] = credentials
				_, err := plugin.Engine.Call(t.Context(), hook, ctx)
				require.Error(t, err)
				assert.NotContains(t, err.Error(), "example-secret")
			}
		})
	}
}

func TestWiroImageRequests(t *testing.T) {
	plugin := newWiroPlugin(t)
	for _, tc := range []struct {
		name, model, path  string
		input, want, facts map[string]any
	}{
		{"qwen", "Qwen-Image-2.1", "qwen/qwen-image-2-1",
			map[string]any{"n": 4, "size": "1024x768", "seed": 0, "negative_prompt": "blur", "guidance_scale": 1.5},
			map[string]any{"prompt": "a garden", "samples": 4, "width": 1024, "height": 768, "seed": 0, "negativePrompt": "blur", "scale": 1.5, "inputImage": []any{}},
			map[string]any{"image_count": 4}},
		{"gpt", "gpt-image-2.5-sunburst", "openai/gpt-image-2-5-sunburst",
			map[string]any{"n": 2, "size": "2400x1600", "quality": "high", "output_format": "webp", "output_compression": 0, "background": "transparent"},
			map[string]any{"prompt": "a garden", "samples": 2, "resolution": "2k", "ratio": "3:2", "quality": "high", "outputFormat": "webp", "outputCompression": 0, "background": "transparent", "inputImage": []any{}, "inputImageMask": []any{}},
			map[string]any{"image_count": 2, "resolution": "2k", "quality": "high"}},
		{"gpt defaults", "gpt-image-2.5-sunburst", "openai/gpt-image-2-5-sunburst", map[string]any{},
			map[string]any{"prompt": "a garden", "samples": 1, "resolution": "1k", "ratio": "1:1", "quality": "low", "outputFormat": "png", "inputImage": []any{}, "inputImageMask": []any{}},
			map[string]any{"image_count": 1, "resolution": "1k", "quality": "low"}},
		{"seedream", "seedream-v5-pro-uncensored", "bytedance/seedream-v5-pro-uncensored",
			map[string]any{"resolution": "2k", "aspect_ratio": "21:9", "watermark": false},
			map[string]any{"prompt": "a garden", "resolution": "2k", "aspectRatio": "21:9", "watermark": "false", "outputFormat": "jpeg", "inputImage": []any{}},
			map[string]any{"image_count": 1, "resolution": "2k"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := map[string]any{"model": "client-alias", "prompt": "a garden"}
			maps.Copy(input, tc.input)
			value, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_image", "decodeRequest"}, map[string]any{
				"model": "client-alias", "upstreamModel": tc.model, "operation": "generate", "body": map[string]any{"kind": "json", "value": input},
			})
			require.NoError(t, err)
			intent := alibabaObject(t, value)
			assert.Equal(t, "client-alias", intent["model"])
			info := &relaycommon.RelayInfo{
				ChannelMeta:     &relaycommon.ChannelMeta{ChannelBaseUrl: "https://api.wiro.ai/v1/", ApiKey: "test-wiro-key", UpstreamModelName: tc.model},
				OriginModelName: "client-alias", TaskRelayInfo: &relaycommon.TaskRelayInfo{PublicTaskID: "task_public"},
			}
			adaptor := taskplugin.New(plugin)
			adaptor.Init(info)
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", nil)
			c.Set("task_request", intent["requestBody"])
			require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
			reader, err := adaptor.BuildRequestBody(c, info)
			require.NoError(t, err)
			var body map[string]any
			require.NoError(t, common.DecodeJson(reader, &body))
			assert.Equal(t, alibabaObject(t, tc.want), body)
			url, err := adaptor.BuildRequestURL(info)
			require.NoError(t, err)
			assert.Equal(t, "https://api.wiro.ai/v1/Run/"+tc.path, url)
			request := httptest.NewRequest(http.MethodPost, url, nil)
			require.NoError(t, adaptor.BuildRequestHeader(c, request, info))
			assert.Equal(t, "test-wiro-key", request.Header.Get("x-api-key"))
			assert.Empty(t, request.Header.Get("Authorization"))
			facts, err := adaptor.ExtractUsageFactsValidated(c, info)
			require.NoError(t, err)
			assert.Equal(t, alibabaObject(t, tc.facts), facts)
			ratios, err := adaptor.EstimateBillingValidated(c, info)
			require.NoError(t, err)
			assert.Equal(t, map[string]float64{"image_count": facts["image_count"].(float64)}, ratios)
		})
	}
}

func TestWiroImageReferences(t *testing.T) {
	plugin := newWiroPlugin(t)
	const modelName = "gpt-image-2.5-sunburst"
	// URL-only edits stay JSON; uploaded files use the existing multipart host.
	value, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_image", "decodeRequest"}, map[string]any{
		"model": modelName, "operation": "edit", "body": map[string]any{"kind": "json", "value": map[string]any{
			"prompt": "edit", "image": []any{"https://cdn.example/1.png", "https://cdn.example/2.png"}, "mask": "https://cdn.example/mask.png",
		}},
	})
	require.NoError(t, err)
	value, err = plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
		"model": modelName, "baseUrl": "https://api.wiro.ai", "apiKey": "test-key", "requestBody": alibabaObject(t, value)["requestBody"],
	})
	require.NoError(t, err)
	descriptor := alibabaObject(t, value)
	assert.NotContains(t, descriptor, "bodyType")
	body := descriptor["body"].(map[string]any)
	assert.Equal(t, []any{"https://cdn.example/1.png", "https://cdn.example/2.png"}, body["inputImage"])
	assert.Equal(t, []any{"https://cdn.example/mask.png"}, body["inputImageMask"])

	var input bytes.Buffer
	writer := multipart.NewWriter(&input)
	for _, field := range []string{"image[]", "image[]", "mask"} {
		part, err := writer.CreateFormFile(field, "image.png")
		require.NoError(t, err)
		_, err = part.Write([]byte("image-bytes"))
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())
	value, err = plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_image", "decodeRequest"}, map[string]any{
		"model": modelName, "operation": "edit", "body": map[string]any{
			"kind": "multipart", "fields": map[string]any{"prompt": []string{"edit"}, "n": []string{"2"}, "output_compression": []string{"0"}},
			"files": []any{
				map[string]any{"field": "image[]", "ref": "request_file:image[]"},
				map[string]any{"field": "image[]", "ref": "request_file:image[]#1"},
				map[string]any{"field": "mask", "ref": "request_file:mask"},
			},
		},
	})
	require.NoError(t, err)
	info := &relaycommon.RelayInfo{
		ChannelMeta:     &relaycommon.ChannelMeta{ChannelBaseUrl: "https://api.wiro.ai", ApiKey: "test-key", UpstreamModelName: modelName},
		OriginModelName: modelName, TaskRelayInfo: &relaycommon.TaskRelayInfo{},
	}
	adaptor := taskplugin.New(plugin)
	adaptor.Init(info)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits", bytes.NewReader(input.Bytes()))
	c.Request.Header.Set("Content-Type", writer.FormDataContentType())
	c.Set("task_request", alibabaObject(t, value)["requestBody"])
	require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
	reader, err := adaptor.BuildRequestBody(c, info)
	require.NoError(t, err)
	request := httptest.NewRequest(http.MethodPost, "https://api.wiro.ai/v1/Run/openai/gpt-image-2-5-sunburst", reader)
	require.NoError(t, adaptor.BuildRequestHeader(c, request, info))
	require.NoError(t, request.ParseMultipartForm(1<<20))
	t.Cleanup(func() { require.NoError(t, request.MultipartForm.RemoveAll()) })
	require.Len(t, request.MultipartForm.File["inputImage"], 2)
	require.Len(t, request.MultipartForm.File["inputImageMask"], 1)
	assert.Equal(t, "2", request.FormValue("samples"))
	assert.Equal(t, "0", request.FormValue("outputCompression"))
	for _, file := range request.MultipartForm.File["inputImage"] {
		reader, err := file.Open()
		require.NoError(t, err)
		data, err := io.ReadAll(reader)
		require.NoError(t, err)
		require.NoError(t, reader.Close())
		assert.Equal(t, "image-bytes", string(data))
	}
}

func TestWiroRejectsInvalidImageRequests(t *testing.T) {
	plugin := newWiroPlugin(t)
	for _, tc := range []struct {
		name, model string
		input       map[string]any
	}{
		{"zero count", "gpt-image-2.5-sunburst", map[string]any{"n": 0}},
		{"negative count", "gpt-image-2.5-sunburst", map[string]any{"n": -1}},
		{"fractional count", "gpt-image-2.5-sunburst", map[string]any{"n": 1.5}},
		{"huge count", "gpt-image-2.5-sunburst", map[string]any{"n": 1e30}},
		{"boolean count", "gpt-image-2.5-sunburst", map[string]any{"n": true}},
		{"string count", "gpt-image-2.5-sunburst", map[string]any{"n": "2"}},
		{"qwen count", "Qwen-Image-2.1", map[string]any{"n": 5}},
		{"seedream count", "seedream-v5-pro-uncensored", map[string]any{"n": 2}},
		{"raw count override", "Qwen-Image-2.1", map[string]any{"samples": 100}},
		{"nested override", "Qwen-Image-2.1", map[string]any{"parameters": map[string]any{"samples": 100}}},
		{"empty prompt", "Qwen-Image-2.1", map[string]any{"prompt": " "}},
		{"conflicting size", "gpt-image-2.5-sunburst", map[string]any{"size": "1024x1024", "resolution": "2k"}},
		{"unknown size", "gpt-image-2.5-sunburst", map[string]any{"size": "999x999"}},
		{"qwen dimension", "Qwen-Image-2.1", map[string]any{"size": "999999x768"}},
		{"qwen steps", "Qwen-Image-2.1", map[string]any{"steps": 101}},
		{"unknown resolution", "seedream-v5-pro-uncensored", map[string]any{"resolution": "4k"}},
		{"mask without image", "gpt-image-2.5-sunburst", map[string]any{"mask": "https://cdn.example/m.png"}},
		{"unsupported mask", "Qwen-Image-2.1", map[string]any{"image": "https://cdn.example/i.png", "mask": "https://cdn.example/m.png"}},
		{"invalid URL", "Qwen-Image-2.1", map[string]any{"image": "file:///tmp/image.png"}},
		{"too many references", "Qwen-Image-2.1", map[string]any{"image": []string{"https://x/1", "https://x/2", "https://x/3", "https://x/4", "https://x/5", "https://x/6", "https://x/7", "https://x/8", "https://x/9", "https://x/10", "https://x/11"}}},
		{"stream", "Qwen-Image-2.1", map[string]any{"stream": true}},
		{"transparent JPEG", "gpt-image-2.5-sunburst", map[string]any{"background": "transparent", "output_format": "jpeg"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := map[string]any{"prompt": "a garden"}
			maps.Copy(body, tc.input)
			_, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_image", "decodeRequest"}, map[string]any{
				"model": tc.model, "operation": "generate", "body": map[string]any{"kind": "json", "value": body},
			})
			require.Error(t, err)
		})
	}
	for _, count := range []string{"", "false", "0", "11", "1.5", "1000000000000000000000000"} {
		_, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_image", "decodeRequest"}, map[string]any{
			"model": "gpt-image-2.5-sunburst", "body": map[string]any{"kind": "multipart", "fields": map[string]any{"prompt": []string{"a garden"}, "n": []string{count}}},
		})
		require.Error(t, err, count)
	}
	// The driver and quota hook also enforce bounds on their normalized input.
	for _, hook := range []string{"buildSubmitRequest", "extractUsage"} {
		_, err := plugin.Engine.Call(t.Context(), hook, map[string]any{
			"model": "Qwen-Image-2.1", "baseUrl": "https://api.wiro.ai", "requestBody": map[string]any{"parameters": map[string]any{"samples": 5}},
		})
		require.Error(t, err, hook)
	}
}

func TestWiroPollingAndImageUsage(t *testing.T) {
	plugin := newWiroPlugin(t)
	value, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse", map[string]any{}, map[string]any{
		"statusCode": 202, "body": map[string]any{"result": true, "taskid": "2221", "socketaccesstoken": "private-socket-token"},
	})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"taskId": "2221", "taskData": map[string]any{"status": "task_queue"}}, alibabaObject(t, value))
	for _, body := range []any{nil, map[string]any{"result": false}, map[string]any{"result": true, "taskid": 2221}} {
		_, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse", map[string]any{}, map[string]any{"body": body})
		require.Error(t, err)
	}
	_, err = plugin.Engine.Call(t.Context(), "parseSubmitResponse", map[string]any{"apiKey": "example-api-key|example-secret"}, map[string]any{
		"body": map[string]any{"result": false, "errors": []any{map[string]any{"code": 96, "message": "Balance $50.00; example-secret: concurrent task limit reached"}}},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "concurrent task limit reached")
	assert.NotContains(t, err.Error(), "$50.00")
	assert.NotContains(t, err.Error(), "example-secret")
	for _, tc := range []struct {
		name, debugError, debugOutput, want string
	}{
		{"debug output", "", "Request started.\nBlocked by content safety.\nTask failed", "Request started.\nBlocked by content safety.\nTask failed"},
		{"debug error", "Invalid input", "Task failed", "Invalid input"},
		{"empty error", " ", "Blocked by content safety", "Blocked by content safety"},
		{"fallback", "", "", "Image generation failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := plugin.Engine.Call(t.Context(), "parseTaskResult", map[string]any{"taskId": "2221"}, map[string]any{
				"result": true, "tasklist": []any{map[string]any{"id": "2221", "status": "task_postprocess_end", "pexit": "1", "debugerror": tc.debugError, "debugoutput": tc.debugOutput}},
			})
			require.NoError(t, err)
			assert.Equal(t, tc.want, alibabaObject(t, result)["reason"])
		})
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/Task/Detail", r.URL.Path)
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "test-key", r.Header.Get("x-api-key"))
		var body map[string]any
		require.NoError(t, common.DecodeJson(r.Body, &body))
		assert.Equal(t, map[string]any{"taskid": "2221"}, body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"result":true,"tasklist":[{"id":"2221","status":"task_queue"}]}`)
	}))
	defer server.Close()
	adaptor := taskplugin.New(plugin)
	adaptor.Init(&relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelBaseUrl: server.URL, ApiKey: "test-key"}})
	task := &model.Task{
		TaskID: "task_public", PrivateData: model.TaskPrivateData{UpstreamTaskID: "2221"},
		Properties: model.Properties{OriginModelName: "alias", UpstreamModelName: "gpt-image-2.5-sunburst"},
	}
	response, err := adaptor.FetchTask(server.URL, "test-key", task, "")
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	image := map[string]any{"contenttype": "image/png", "url": "https://cdn.example/result.png"}
	secondImage := map[string]any{"contenttype": "image/png", "url": "https://cdn.example/result2.png"}
	for _, tc := range []struct {
		name, status string
		patch        map[string]any
		want         string
		count        int
	}{
		{"queued", "task_queue", nil, "QUEUED", 0},
		{"stderr is nonterminal", "task_error", map[string]any{"pexit": "1"}, "IN_PROGRESS", 0},
		{"process exited", "task_end", map[string]any{"pexit": "0"}, "IN_PROGRESS", 0},
		{"postprocessing", "task_postprocess_start", nil, "IN_PROGRESS", 0},
		{"future status", "future_status", nil, "UNKNOWN", 0},
		{"cancelled", "task_cancel", nil, "FAILURE", 0},
		{"exit failed", "task_postprocess_end", map[string]any{"pexit": "1"}, "FAILURE", 0},
		{"missing exit", "task_postprocess_end", nil, "UNKNOWN", 0},
		{"no payload", "task_postprocess_end", map[string]any{"pexit": "0", "outputs": []any{map[string]any{"contenttype": "image/png"}}}, "FAILURE", 0},
		{"images only", "task_postprocess_end", map[string]any{"pexit": "0", "outputs": []any{image, secondImage, map[string]any{"contenttype": "text/plain", "url": "https://cdn.example/info.txt"}, map[string]any{"contenttype": "image/png"}}}, "SUCCESS", 2},
		{"wrong task", "task_postprocess_end", map[string]any{"id": "wrong", "pexit": "0", "outputs": []any{image}}, "UNKNOWN", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			upstream := map[string]any{"id": "2221", "status": tc.status}
			maps.Copy(upstream, tc.patch)
			body := map[string]any{"result": true, "tasklist": []any{upstream}}
			encoded, err := common.Marshal(body)
			require.NoError(t, err)
			result, err := adaptor.ParseTaskResult(task, &http.Response{StatusCode: http.StatusOK}, encoded)
			require.NoError(t, err)
			assert.Equal(t, tc.want, result.Status)
			if tc.count == 0 {
				assert.Empty(t, result.UsageFacts)
				return
			}
			assert.Equal(t, map[string]any{"image_count": float64(tc.count)}, result.UsageFacts)
			value, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_image", "render"}, map[string]any{}, map[string]any{"created_at": 1, "data": body})
			require.NoError(t, err)
			assert.Equal(t, map[string]any{"created": float64(1), "data": []any{map[string]any{"url": "https://cdn.example/result.png"}, map[string]any{"url": "https://cdn.example/result2.png"}}}, alibabaObject(t, value))
		})
	}
	for _, outputs := range [][]any{nil, {image, secondImage}} {
		value, err := plugin.Engine.Call(t.Context(), "extractUsageOnComplete", map[string]any{"model": "seedream-v5-pro-uncensored"}, map[string]any{"status": "SUCCESS"}, map[string]any{
			"tasklist": []any{map[string]any{"outputs": outputs}},
		})
		require.NoError(t, err)
		assert.Empty(t, alibabaObject(t, value), "invalid output counts must preserve reserved usage")
	}
}
