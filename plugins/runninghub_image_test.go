package plugins_test

import (
	"os"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunningHubImageWorkflow(t *testing.T) {
	source, err := os.ReadFile("custom/runninghub-image/plugin.js")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().Register(string(source), jsplugin.Options{})
	require.NoError(t, err)
	decode := func(operation string, body map[string]any) (any, error) {
		return plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_image", "decodeRequest"}, map[string]any{
			"model": "qwen-image-2.1-runninghub", "operation": operation, "body": body,
		})
	}

	t.Run("generation graph uses exact size and batch", func(t *testing.T) {
		decoded, err := decode("generate", map[string]any{"kind": "json", "value": map[string]any{
			"prompt": "a blue cup", "size": "1024x768", "quality": "high", "n": 2,
		}})
		require.NoError(t, err)
		intent := alibabaObject(t, decoded)
		ctx := map[string]any{"baseUrl": "https://www.runninghub.cn", "apiKey": "test-key", "requestBody": intent["requestBody"]}
		usage, err := plugin.Engine.Call(t.Context(), "extractUsage", ctx)
		require.NoError(t, err)
		assert.Equal(t, float64(2), alibabaObject(t, usage)["image_count"])
		submission, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
		require.NoError(t, err)
		body := alibabaObject(t, alibabaObject(t, submission)["body"])
		assert.Equal(t, "2125923289074847746", body["workflowId"])
		var graph map[string]struct {
			Inputs map[string]any `json:"inputs"`
		}
		require.NoError(t, common.UnmarshalJsonStr(body["workflow"].(string), &graph))
		assert.Equal(t, map[string]any{"width": float64(1024), "height": float64(768), "batch_size": float64(2)}, graph["459:456"].Inputs)
		assert.Equal(t, "a blue cup", graph["459:474"].Inputs["prompt"])
		assert.NotContains(t, graph["459:474"].Inputs, "images.image_1")
	})

	t.Run("invalid inputs rejected before submission", func(t *testing.T) {
		for _, tc := range []struct {
			field string
			value any
		}{
			{"n", 0}, {"n", 11}, {"n", 1.5}, {"size", "4096x4096"},
			{"size", "1023x768"}, {"background", "transparent"}, {"stream", true},
		} {
			_, err := decode("generate", map[string]any{"kind": "json", "value": map[string]any{
				"prompt": "a blue cup", tc.field: tc.value,
			}})
			assert.ErrorContains(t, err, tc.field)
		}
	})

	t.Run("edit uses multipart reference placeholders", func(t *testing.T) {
		decoded, err := decode("edit", map[string]any{
			"kind": "multipart", "fields": map[string]any{"prompt": []any{"change the background"}},
			"files": []any{
				map[string]any{"field": "image[]", "ref": "request_file:image[]", "size": 15},
				map[string]any{"field": "image[]", "ref": "request_file:image[]#1", "size": 15},
			},
		})
		require.NoError(t, err)
		submission, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"baseUrl": "https://www.runninghub.cn", "apiKey": "test-key", "requestBody": alibabaObject(t, decoded)["requestBody"],
		})
		require.NoError(t, err)
		body := alibabaObject(t, alibabaObject(t, submission)["body"])
		assert.Contains(t, body["workflow"], "ETN_LoadImageBase64")
		nodes := body["nodeInfoList"].([]any)
		require.Len(t, nodes, 2)
		secondImage := alibabaObject(t, alibabaObject(t, nodes[1])["fieldValue"])
		assert.Equal(t, "request_file:image[]#1", secondImage["__fileRef"])
		assert.Equal(t, "base64", secondImage["encoding"])
	})

	t.Run("edit supports three multipart reference images", func(t *testing.T) {
		decoded, err := decode("edit", map[string]any{
			"kind": "multipart", "fields": map[string]any{"prompt": []any{"combine all references"}},
			"files": []any{
				map[string]any{"field": "image[]", "ref": "request_file:image[]", "size": 15},
				map[string]any{"field": "image[]", "ref": "request_file:image[]#1", "size": 15},
				map[string]any{"field": "image[]", "ref": "request_file:image[]#2", "size": 15},
			},
		})
		require.NoError(t, err)
		submission, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"baseUrl": "https://www.runninghub.cn", "apiKey": "test-key", "requestBody": alibabaObject(t, decoded)["requestBody"],
		})
		require.NoError(t, err)
		body := alibabaObject(t, alibabaObject(t, submission)["body"])
		nodes := body["nodeInfoList"].([]any)
		require.Len(t, nodes, 3)
		assert.Equal(t, "470", alibabaObject(t, nodes[0])["nodeId"])
		assert.Equal(t, "475", alibabaObject(t, nodes[1])["nodeId"])
		assert.Equal(t, "476", alibabaObject(t, nodes[2])["nodeId"])
		thirdImage := alibabaObject(t, alibabaObject(t, nodes[2])["fieldValue"])
		assert.Equal(t, "request_file:image[]#2", thirdImage["__fileRef"])
		var graph map[string]struct {
			Inputs map[string]any `json:"inputs"`
		}
		require.NoError(t, common.UnmarshalJsonStr(body["workflow"].(string), &graph))
		assert.Equal(t, []any{"476", float64(0)}, graph["459:474"].Inputs["images.image_3"])
	})

	t.Run("edit supports three reference image URLs", func(t *testing.T) {
		decoded, err := decode("edit", map[string]any{"kind": "json", "value": map[string]any{
			"prompt": "combine all references",
			"image":  []any{"https://example.com/1.png", "https://example.com/2.png", "https://example.com/3.png"},
		}})
		require.NoError(t, err)
		submission, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
			"baseUrl": "https://www.runninghub.cn", "apiKey": "test-key", "requestBody": alibabaObject(t, decoded)["requestBody"],
		})
		require.NoError(t, err)
		body := alibabaObject(t, alibabaObject(t, submission)["body"])
		nodes := body["nodeInfoList"].([]any)
		require.Len(t, nodes, 3)
		var graph map[string]struct {
			ClassType string         `json:"class_type"`
			Inputs    map[string]any `json:"inputs"`
		}
		require.NoError(t, common.UnmarshalJsonStr(body["workflow"].(string), &graph))
		assert.Equal(t, "LoadImage", graph["476"].ClassType)
		assert.Equal(t, []any{"476", float64(0)}, graph["459:474"].Inputs["images.image_3"])
	})

	t.Run("rejects more than three reference images", func(t *testing.T) {
		_, err := decode("edit", map[string]any{
			"kind": "multipart", "fields": map[string]any{"prompt": []any{"too many"}},
			"files": []any{
				map[string]any{"field": "image[]", "ref": "request_file:image[]", "size": 15},
				map[string]any{"field": "image[]", "ref": "request_file:image[]#1", "size": 15},
				map[string]any{"field": "image[]", "ref": "request_file:image[]#2", "size": 15},
				map[string]any{"field": "image[]", "ref": "request_file:image[]#3", "size": 15},
			},
		})
		assert.ErrorContains(t, err, "one to three reference images")
	})

	t.Run("bills and renders only unique output images", func(t *testing.T) {
		url := "https://rh-comfyui01.tos-cn-beijing.volces.com/result.png"
		image := map[string]any{"nodeId": "461", "outputType": "png", "url": url}
		result := map[string]any{"status": "SUCCESS", "results": []any{image, image,
			map[string]any{"nodeId": "472", "outputType": "png", "url": url + "?comparison"},
			map[string]any{"nodeId": "461", "outputType": "png", "url": "https://example.com/unexpected.png"},
		}}
		status, err := plugin.Engine.Call(t.Context(), "parseTaskResult", nil, result)
		require.NoError(t, err)
		assert.Equal(t, "SUCCESS", alibabaObject(t, status)["status"])
		facts, err := plugin.Engine.Call(t.Context(), "extractUsageOnComplete", nil, status, result)
		require.NoError(t, err)
		assert.Equal(t, float64(1), alibabaObject(t, facts)["image_count"])
		rendered, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_image", "render"},
			map[string]any{"body": map[string]any{"kind": "json", "value": map[string]any{"output_format": "webp"}}},
			map[string]any{"data": result},
		)
		require.NoError(t, err)
		assert.Equal(t, []any{map[string]any{"url": url + "?x-tos-process=image/format,webp"}}, alibabaObject(t, rendered)["data"])
	})
}
