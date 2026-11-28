package plugins_test

import (
	"os"
	"testing"

	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLocalH3GatewayVideoProtocol(t *testing.T) {
	source, err := os.ReadFile("custom/local-h3/plugin.js")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().Register(string(source), jsplugin.Options{Key: "local-h3"})
	require.NoError(t, err)
	assert.Contains(t, plugin.Meta.Upstreams, "new_api")

	decoded, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
		"model": "h3-nsfw-opt", "body": map[string]any{"kind": "json", "value": map[string]any{
			"model": "h3-nsfw-opt", "duration": 5, "resolution": "768P", "ratio": "9:16", "enable_continuation": false,
			"content": []any{map[string]any{"type": "text", "text": "hello"}, map[string]any{"type": "image_url", "role": "reference_image", "image_url": map[string]any{"url": "https://example.com/image.png"}}},
		}},
	})
	require.NoError(t, err)
	intent := alibabaObject(t, decoded)
	request := intent["requestBody"]
	for _, tc := range []struct {
		name, kind, path, model string
	}{
		{"gateway", "new_api", "/v1/videos", "h3-nsfw-opt"},
		{"vendor", "vendor", "/v2/video_generation", "h3-nsfw"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := map[string]any{"baseUrl": "https://example.com/", "apiKey": "token", "upstream": map[string]any{"kind": tc.kind}, "requestBody": request}
			result, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
			require.NoError(t, err)
			descriptor := alibabaObject(t, result)
			assert.Equal(t, "https://example.com"+tc.path, descriptor["url"])
			assert.Equal(t, "Bearer token", descriptor["headers"].(map[string]any)["Authorization"])
			body := descriptor["body"].(map[string]any)
			assert.Equal(t, tc.model, body["model"])
			assert.Equal(t, float64(5), body["duration"])
			assert.Equal(t, "768P", body["resolution"])
			assert.Equal(t, "9:16", body["ratio"])
			assert.Equal(t, false, body["enable_continuation"])
			assert.Len(t, body["content"], 2)
		})
	}
	usage, err := plugin.Engine.Call(t.Context(), "extractUsage", map[string]any{"requestBody": request})
	require.NoError(t, err)
	assert.Equal(t, float64(5), alibabaObject(t, usage)["seconds"])
	for _, duration := range []any{0, 16, 4.5} {
		_, err = plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
			"model": "h3-nsfw", "body": map[string]any{"kind": "json", "value": map[string]any{"prompt": "hello", "duration": duration}},
		})
		assert.Error(t, err)
	}

	result, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse", map[string]any{}, map[string]any{"body": map[string]any{"id": "task_upstream"}})
	require.NoError(t, err)
	assert.Equal(t, "task_upstream", alibabaObject(t, result)["taskId"])
	ctx := map[string]any{"baseUrl": "https://example.com", "apiKey": "token", "taskId": "task_upstream", "upstreamTaskId": "task_upstream", "artifactKey": "video", "clientRequest": map[string]any{"method": "GET"}, "upstream": map[string]any{"kind": "new_api"}}
	result, err = plugin.Engine.Call(t.Context(), "buildQueryRequest", ctx)
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/v1/videos/task_upstream", alibabaObject(t, result)["url"])
	result, err = plugin.Engine.Call(t.Context(), "buildContentRequest", ctx)
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/v1/videos/task_upstream/content", alibabaObject(t, result)["url"])
	for _, tc := range []struct{ status, expected string }{{"queued", "QUEUED"}, {"processing", "IN_PROGRESS"}, {"succeeded", "SUCCESS"}, {"failed", "FAILURE"}, {"unexpected", "UNKNOWN"}} {
		result, err = plugin.Engine.Call(t.Context(), "parseTaskResult", ctx, map[string]any{"status": tc.status, "progress": "50%", "error": map[string]any{"message": "failure"}})
		require.NoError(t, err)
		parsed := alibabaObject(t, result)
		assert.Equal(t, tc.expected, parsed["status"])
		assert.Equal(t, "50%", parsed["progress"])
	}
	result, err = plugin.Engine.Call(t.Context(), "parseTaskResult", map[string]any{}, map[string]any{"task": map[string]any{"status": "succeeded", "progress": map[string]any{"percent": 100}}})
	require.NoError(t, err)
	assert.Equal(t, "SUCCESS", alibabaObject(t, result)["status"])
}

func TestLocalH3FileUploadReference(t *testing.T) {
	source, err := os.ReadFile("custom/local-h3/plugin.js")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().Register(string(source), jsplugin.Options{Key: "local-h3"})
	require.NoError(t, err)

	const assetID = "task_uploaded"
	upload, err := plugin.Engine.CallPath(t.Context(), "native", []string{"upload"}, map[string]any{
		"body": map[string]any{"kind": "multipart", "fields": map[string]any{"model": []string{"h3-nsfw"}},
			"files": []any{map[string]any{"field": "file", "filename": "person.png", "mimeType": "image/png", "size": 2048, "ref": "request_file:file"}}},
	})
	require.NoError(t, err)
	intent := alibabaObject(t, upload)
	assert.Equal(t, "h3-nsfw", intent["model"])
	assert.Equal(t, "file_upload", intent["action"])

	ctx := map[string]any{"baseUrl": "https://h3.example", "apiKey": "h3-key", "action": intent["action"], "requestBody": intent["requestBody"], "publicTaskId": assetID}
	descriptor, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
	require.NoError(t, err)
	submit := alibabaObject(t, descriptor)
	assert.Equal(t, "https://h3.example/v1/files", submit["url"])
	assert.Equal(t, "multipart", submit["bodyType"])
	part := alibabaObject(t, submit["parts"].([]any)[0])
	assert.Equal(t, "file", part["name"])
	assert.Equal(t, "request_file:file", part["fileRef"])
	assert.Equal(t, "person.png", part["filename"])
	ctx["upstream"] = map[string]any{"kind": "new_api"}
	descriptor, err = plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
	require.NoError(t, err)
	assert.Equal(t, "https://h3.example/local-h3/v1/files", alibabaObject(t, descriptor)["url"])
	delete(ctx, "upstream")

	parsed, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse", ctx, map[string]any{"body": map[string]any{
		"id": "file_abc123", "input_name": "api/file_abc123.png", "kind": "image", "width": 640, "height": 480, "size": 2048,
	}})
	require.NoError(t, err)
	parsedSubmit := alibabaObject(t, parsed)
	assert.Equal(t, assetID, parsedSubmit["taskId"])
	assert.Equal(t, "SUCCESS", alibabaObject(t, parsedSubmit["immediate"])["status"])
	asset := parsedSubmit["taskData"].(map[string]any)
	assert.Equal(t, "file_abc123", asset["fileId"])
	assert.Equal(t, "image", asset["kind"])
	assert.NotEmpty(t, asset["credential"])

	rendered, err := plugin.Engine.CallPath(t.Context(), "native", []string{"uploaded"}, map[string]any{},
		map[string]any{"task_id": assetID, "action": "file_upload", "status": "SUCCESS", "data": asset})
	require.NoError(t, err)
	assert.Equal(t, assetID, alibabaObject(t, rendered)["id"])
	assert.Equal(t, "file_abc123", alibabaObject(t, rendered)["file_id"])

	usage, err := plugin.Engine.Call(t.Context(), "extractUsage", map[string]any{"action": "file_upload", "requestBody": intent["requestBody"]})
	require.NoError(t, err)
	assert.EqualValues(t, 0, alibabaObject(t, usage)["seconds"])

	decoded, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
		"model": "h3-nsfw", "body": map[string]any{"kind": "json", "value": map[string]any{
			"prompt": "a person", "seconds": 5, "reference_images": []string{assetID, "https://example.com/background.png"},
		}},
	})
	require.NoError(t, err)
	video := alibabaObject(t, decoded)
	assert.Equal(t, []any{assetID}, video["originTaskIds"])
	genCtx := map[string]any{"baseUrl": "https://h3.example", "apiKey": "h3-key", "action": video["action"], "requestBody": video["requestBody"],
		"originTasks": []any{map[string]any{"taskId": assetID, "action": "file_upload", "status": "SUCCESS", "data": asset}}}
	submitted, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", genCtx)
	require.NoError(t, err)
	content := alibabaObject(t, submitted)["body"].(map[string]any)["content"].([]any)
	assert.Equal(t, "mm_file://file_abc123", alibabaObject(t, content[1].(map[string]any))["image_url"].(map[string]any)["url"])
	assert.Equal(t, "https://example.com/background.png", alibabaObject(t, content[2].(map[string]any))["image_url"].(map[string]any)["url"])

	genCtx["apiKey"] = "another-key"
	_, err = plugin.Engine.Call(t.Context(), "buildSubmitRequest", genCtx)
	require.ErrorContains(t, err, "another channel")
	delete(genCtx, "originTasks")
	genCtx["apiKey"] = "h3-key"
	_, err = plugin.Engine.Call(t.Context(), "buildSubmitRequest", genCtx)
	require.ErrorContains(t, err, "successful H3 image upload")

	for _, body := range []map[string]any{
		{"kind": "multipart", "fields": map[string]any{"model": []string{"h3-unknown"}}, "files": []any{map[string]any{"field": "file", "filename": "person.png", "mimeType": "image/png", "size": 1, "ref": "request_file:file"}}},
		{"kind": "multipart", "fields": map[string]any{"model": []string{"h3-nsfw"}}, "files": []any{map[string]any{"field": "file", "filename": "person.bmp", "mimeType": "image/bmp", "size": 1, "ref": "request_file:file"}}},
		{"kind": "multipart", "fields": map[string]any{"model": []string{"h3-nsfw"}}, "files": []any{}},
	} {
		_, err = plugin.Engine.CallPath(t.Context(), "native", []string{"upload"}, map[string]any{"body": body})
		assert.Error(t, err)
	}
	_, err = plugin.Engine.Call(t.Context(), "parseSubmitResponse", ctx, map[string]any{"body": map[string]any{"id": "task_not_a_file", "kind": "image"}})
	require.ErrorContains(t, err, "file ID")
}
