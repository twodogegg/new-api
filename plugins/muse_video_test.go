package plugins_test

import (
	"os"
	"testing"

	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMuseVideo(t *testing.T) {
	source, err := os.ReadFile("custom/muse-video/plugin.js")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().Register(string(source), jsplugin.Options{Key: "muse-video"})
	require.NoError(t, err)
	decode := func(body map[string]any) map[string]any {
		value, callErr := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{"model": "muse-video", "body": body})
		require.NoError(t, callErr)
		return alibabaObject(t, value)
	}
	intent := decode(map[string]any{"kind": "json", "value": map[string]any{"prompt": "a cat", "seconds": "4", "size": "720x1280", "input_reference": "https://example.com/image.png"}})
	request := intent["requestBody"].(map[string]any)
	assert.Equal(t, float64(4), request["duration"])
	assert.Equal(t, "image_to_video", intent["action"])
	value, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{"baseUrl": "https://example.com/muse", "apiKey": "example", "upstreamModel": "muse-video", "requestBody": request})
	require.NoError(t, err)
	descriptor := alibabaObject(t, value)
	assert.Equal(t, "https://example.com/muse/v1/videos", descriptor["url"])
	assert.Equal(t, "muse-video", descriptor["body"].(map[string]any)["model"])
	multipart := decode(map[string]any{"kind": "multipart", "fields": map[string]any{"prompt": []string{"a cat"}}, "files": []any{map[string]any{"field": "input_reference", "ref": "request_file:input_reference", "mimeType": "image/png"}}})
	images := multipart["requestBody"].(map[string]any)["images"].([]any)
	assert.Equal(t, "request_file:input_reference", images[0].(map[string]any)["__fileRef"])
	for _, body := range []map[string]any{{"prompt": "a", "seconds": 0}, {"prompt": "a", "duration": true}, {"prompt": "a", "seconds": 3601}, {"prompt": "a", "input_reference": "file:///secret"}} {
		_, err = plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{"model": "muse-video", "body": map[string]any{"kind": "json", "value": body}})
		assert.Error(t, err)
	}
	value, err = plugin.Engine.Call(t.Context(), "extractUsage", map[string]any{})
	require.NoError(t, err)
	assert.EqualValues(t, 1, alibabaObject(t, value)["video_count"])
	for input, expected := range map[string]string{"queued": "QUEUED", "processing": "IN_PROGRESS", "completed": "SUCCESS", "failed": "FAILURE", "new": "UNKNOWN"} {
		value, err = plugin.Engine.Call(t.Context(), "parseTaskResult", map[string]any{}, map[string]any{"status": input, "progress": 50, "error": "failed"})
		require.NoError(t, err)
		assert.Equal(t, expected, alibabaObject(t, value)["status"])
	}
	ctx := map[string]any{"baseUrl": "https://example.com/muse", "apiKey": "example", "artifactKey": "video", "clientRequest": map[string]any{"method": "GET"}, "data": map[string]any{"result": map[string]any{"filename": "abcdef.mp4", "url": "http://localhost:18610/v1/media/abcdef.mp4"}}}
	value, err = plugin.Engine.Call(t.Context(), "buildContentRequest", ctx)
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/muse/v1/media/abcdef.mp4", alibabaObject(t, value)["url"])
	assert.Equal(t, "GET", alibabaObject(t, value)["method"])
	ctx["clientRequest"] = map[string]any{"method": "HEAD"}
	value, err = plugin.Engine.Call(t.Context(), "buildContentRequest", ctx)
	require.NoError(t, err)
	assert.Equal(t, "GET", alibabaObject(t, value)["method"])
	ctx["data"] = map[string]any{"result": map[string]any{"filename": "../secret.mp4"}}
	_, err = plugin.Engine.Call(t.Context(), "buildContentRequest", ctx)
	assert.Error(t, err)
}
