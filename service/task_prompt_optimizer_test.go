package service

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTaskPromptOptimizerReplacesOnlyThePrompt(t *testing.T) {
	var received taskPromptOptimizerChatRequest
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/v1/chat/completions", r.URL.Path)
		require.Equal(t, "Bearer optimizer-key", r.Header.Get("Authorization"))
		require.NoError(t, common.DecodeJson(r.Body, &received))
		fenced := "```text\nintegrated_multimodal_description: [Shot 1] rewritten\noverall_soundscape: waves\nnon_diegetic_music: N/A\n```"
		payload, err := common.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": fenced}}}})
		require.NoError(t, err)
		_, _ = w.Write(payload)
	}))
	defer upstream.Close()

	optimizer := kitdto.TaskPromptOptimizer{
		Enabled: true, Models: []string{"minimax-h3"}, BaseURL: upstream.URL + "/v1/", APIKey: "optimizer-key", Model: "vision",
	}
	require.NoError(t, optimizer.Validate())
	require.True(t, optimizer.AppliesTo("minimax-h3"))
	assert.False(t, optimizer.AppliesTo("minimax-h3-standard"), "the plain variant keeps the caller's prompt")

	request := map[string]any{
		"prompt": "海边散步", "seconds": 5, "aspect_ratio": "16:9", "resolution": "480",
		"reference_images": []string{"https://media.example/a.jpg"},
	}
	require.NoError(t, OptimizeTaskPrompt(t.Context(), optimizer, "", request))
	assert.Equal(t, "integrated_multimodal_description: [Shot 1] rewritten\noverall_soundscape: waves\nnon_diegetic_music: N/A", request["prompt"])
	assert.Equal(t, 5, request["seconds"])
	assert.Equal(t, []string{"https://media.example/a.jpg"}, request["reference_images"])

	assert.Equal(t, "vision", received.Model)
	require.Len(t, received.Messages, 2)
	assert.Equal(t, "system", received.Messages[0].Role)
	assert.Contains(t, received.Messages[0].Content, "non_diegetic_music")
	parts, ok := received.Messages[1].Content.([]any)
	require.True(t, ok)
	require.Len(t, parts, 3)
	assert.Contains(t, parts[0].(map[string]any)["text"], "海边散步")
	assert.Contains(t, parts[0].(map[string]any)["text"], "reference images: 1")
	assert.Equal(t, "<Picture 1> (reference_image):", parts[1].(map[string]any)["text"])
	assert.Equal(t, map[string]any{"url": "https://media.example/a.jpg", "detail": "high"}, parts[2].(map[string]any)["image_url"])
}

func TestTaskPromptOptimizerDeepSeekDownloadsImages(t *testing.T) {
	fetch := system_setting.GetFetchSetting()
	originalFetch, originalClient := *fetch, httpClient
	fetch.EnableSSRFProtection = false
	httpClient = http.DefaultClient
	t.Cleanup(func() { *fetch, httpClient = originalFetch, originalClient })

	png, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/aFoAAAAASUVORK5CYII=")
	require.NoError(t, err)
	var received taskPromptOptimizerChatRequest
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/image" {
			_, _ = w.Write(png)
			return
		}
		if r.URL.Path != "/chat/completions" {
			http.NotFound(w, r)
			return
		}
		require.NoError(t, common.DecodeJson(r.Body, &received))
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"optimized"}}]}`))
	}))
	defer upstream.Close()
	optimizer := kitdto.TaskPromptOptimizer{BaseURL: upstream.URL, APIKey: "k", Model: "deepseek-v4.1-flash"}
	request := map[string]any{"prompt": "describe", "reference_images": []string{upstream.URL + "/image"}}
	require.NoError(t, OptimizeTaskPrompt(t.Context(), optimizer, "", request))
	parts := received.Messages[1].Content.([]any)
	assert.Equal(t, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(png), parts[2].(map[string]any)["image_url"].(map[string]any)["url"])
	assert.Equal(t, "optimized", request["prompt"])
	assert.Equal(t, []string{upstream.URL + "/image"}, request["reference_images"])

	request["prompt"] = "original"
	request["reference_images"] = []string{upstream.URL + "/missing"}
	require.Error(t, OptimizeTaskPrompt(t.Context(), optimizer, "", request))
	assert.Equal(t, "original", request["prompt"])
}

func TestTaskPromptOptimizerDecodedImages(t *testing.T) {
	content, err := taskPromptOptimizerContent("compare", map[string]any{
		"reference_images": []any{"https://media.example/1.png", "https://media.example/2.png"},
	})
	require.NoError(t, err)
	parts, ok := content.([]TaskPromptOptimizerContentPart)
	require.True(t, ok)
	require.Len(t, parts, 5)
	assert.Equal(t, "<Picture 1> (reference_image):", parts[1].Text)
	assert.Equal(t, "https://media.example/1.png", parts[2].ImageURL.URL)
	assert.Equal(t, "<Picture 2> (reference_image):", parts[3].Text)
	assert.Equal(t, "https://media.example/2.png", parts[4].ImageURL.URL)
	for _, refs := range []any{[]any{42}, []any{"file://private"}, []any{"https://user:pass@example.com/a"}, make([]string, 10)} {
		_, err = taskPromptOptimizerContent("prompt", map[string]any{"reference_images": refs})
		require.Error(t, err)
	}
	text, err := taskPromptOptimizerContent("prompt", nil)
	require.NoError(t, err)
	assert.IsType(t, "", text)
}

func TestTaskPromptOptimizerUsesConfiguredInstructions(t *testing.T) {
	var received taskPromptOptimizerChatRequest
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, common.DecodeJson(r.Body, &received))
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"optimized"}}]}`))
	}))
	defer upstream.Close()

	for _, tc := range []struct {
		name       string
		configured string
		want       string
	}{
		{"configured", "User's own optimizer instruction", "User's own optimizer instruction"},
		{"empty", "", defaultTaskPromptOptimizerSystemPrompt},
		{"whitespace only", " \n\t ", defaultTaskPromptOptimizerSystemPrompt},
	} {
		t.Run(tc.name, func(t *testing.T) {
			optimizer := kitdto.TaskPromptOptimizer{BaseURL: upstream.URL, APIKey: "k", Model: "vision", SystemPrompt: tc.configured}
			_, err := RequestOptimizedTaskPrompt(t.Context(), upstream.Client(), optimizer, "original user prompt")
			require.NoError(t, err)
			require.Len(t, received.Messages, 2)
			assert.Equal(t, "system", received.Messages[0].Role)
			assert.Equal(t, tc.want, received.Messages[0].Content)
			assert.Equal(t, "original user prompt", received.Messages[1].Content)
		})
	}
}

func TestTaskPromptOptimizerFailuresLeaveTheRequestUntouched(t *testing.T) {
	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
	}{
		{"http error", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"invalid key"}}`))
		}},
		{"no choices", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"choices":[]}`))
		}},
		{"blank completion", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"  \n "}}]}`))
		}},
		{"not json", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`<html>gateway</html>`))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			upstream := httptest.NewServer(tc.handler)
			defer upstream.Close()
			optimizer := kitdto.TaskPromptOptimizer{
				Enabled: true, Models: []string{"minimax-h3"}, BaseURL: upstream.URL, APIKey: "k", Model: "m",
			}
			request := map[string]any{"prompt": "original"}
			require.Error(t, OptimizeTaskPrompt(t.Context(), optimizer, "", request))
			assert.Equal(t, "original", request["prompt"])
		})
	}
}

func TestH3OptimizersUseConfiguredModelAndDoNotFallback(t *testing.T) {
	for _, modelName := range []string{"h3-opt", "h3-nsfw-opt"} {
		t.Run(modelName, func(t *testing.T) {
			calls := 0
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				var request taskPromptOptimizerChatRequest
				require.NoError(t, common.DecodeJson(r.Body, &request))
				assert.Equal(t, "configured-model", request.Model)
				http.Error(w, "optimizer unavailable", http.StatusBadGateway)
			}))
			defer upstream.Close()
			optimizer := kitdto.TaskPromptOptimizer{BaseURL: upstream.URL, APIKey: "test", Model: "configured-model"}
			request := map[string]any{"model": modelName, "prompt": "original"}
			require.Error(t, OptimizeTaskPrompt(t.Context(), optimizer, "", request))
			assert.Equal(t, 1, calls)
			assert.Equal(t, "original", request["prompt"])
		})
	}
}

func TestH3OptimizersAcceptStructuredOutput(t *testing.T) {
	for _, modelName := range []string{"h3-opt", "h3-nsfw-opt"} {
		t.Run(modelName, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"subject_definitions: subject\nsummary: rewritten"}}]}`))
			}))
			defer upstream.Close()
			optimizer := kitdto.TaskPromptOptimizer{BaseURL: upstream.URL, APIKey: "test", Model: "configured-model"}
			request := map[string]any{"model": modelName, "prompt": "original"}
			require.NoError(t, OptimizeTaskPrompt(t.Context(), optimizer, "", request))
			assert.Equal(t, "subject_definitions: subject\nsummary: rewritten", request["prompt"])
		})
	}
}

func TestTaskPromptOptimizerSkipsRequestsWithoutATextPrompt(t *testing.T) {
	optimizer := kitdto.TaskPromptOptimizer{Enabled: true, Models: []string{"minimax-h3"}, APIKey: "k", Model: "m"}
	for _, request := range []map[string]any{{}, {"prompt": "   "}, {"prompt": 42}} {
		// No base URL is reachable: a request that is skipped must not try to
		// call anything.
		require.NoError(t, OptimizeTaskPrompt(t.Context(), optimizer, "", request))
	}
}

func TestTaskPromptOptimizerValidation(t *testing.T) {
	valid := func() kitdto.TaskPromptOptimizer {
		return kitdto.TaskPromptOptimizer{Enabled: true, Models: []string{"minimax-h3"}, BaseURL: "https://api.example.com/v1", APIKey: "k", Model: "m"}
	}
	configured := valid()
	assert.NoError(t, configured.Validate())
	disabled := kitdto.TaskPromptOptimizer{Enabled: false}
	assert.NoError(t, disabled.Validate(), "a disabled optimizer needs no configuration")

	for _, tc := range []struct {
		name   string
		mutate func(*kitdto.TaskPromptOptimizer)
	}{
		{"no models", func(o *kitdto.TaskPromptOptimizer) { o.Models = nil }},
		{"blank model name", func(o *kitdto.TaskPromptOptimizer) { o.Models = []string{" "} }},
		{"relative base url", func(o *kitdto.TaskPromptOptimizer) { o.BaseURL = "api.example.com" }},
		{"blank key", func(o *kitdto.TaskPromptOptimizer) { o.APIKey = "  " }},
		{"blank model", func(o *kitdto.TaskPromptOptimizer) { o.Model = "" }},
		{"negative timeout", func(o *kitdto.TaskPromptOptimizer) { o.TimeoutSeconds = -1 }},
		{"timeout too large", func(o *kitdto.TaskPromptOptimizer) {
			o.TimeoutSeconds = kitdto.MaxTaskPromptOptimizerTimeoutSeconds + 1
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			optimizer := valid()
			tc.mutate(&optimizer)
			require.Error(t, optimizer.Validate())
		})
	}
	resolved := valid()
	assert.Equal(t, kitdto.DefaultTaskPromptOptimizerTimeoutSeconds, int(resolved.Timeout().Seconds()))
}

func TestTaskPromptOptimizerUserMessageCountsReferenceMedia(t *testing.T) {
	for _, tc := range []struct {
		name    string
		request map[string]any
		want    []string
		absent  []string
	}{
		{
			// A decoded task plugin request holds a JS array as []any; the
			// optimizer must recognize it, or it announces a text-only request
			// and the model returns the three-field text-only structure.
			name: "decoded plugin request with a reference image",
			request: map[string]any{
				"prompt": "a leaf", "seconds": 4,
				"reference_images": []any{"https://media.example/a.png"},
			},
			want:   []string{"reference images: 1", "reference media present: yes"},
			absent: []string{"reference media present: no"},
		},
		{
			name: "reference video array",
			request: map[string]any{
				"prompt": "a leaf", "reference_videos": []any{"https://media.example/a.mp4", "https://media.example/b.mp4"},
			},
			want:   []string{"reference videos: 2", "reference media present: yes"},
			absent: []string{"reference media present: no"},
		},
		{
			name: "single reference video string",
			request: map[string]any{
				"prompt": "a leaf", "reference_video": "https://media.example/a.mp4",
			},
			want:   []string{"reference videos: 1", "reference media present: yes"},
			absent: []string{"reference media present: no"},
		},
		{
			name: "text only",
			request: map[string]any{
				"prompt": "a leaf", "seconds": 4, "reference_images": []any{},
			},
			want:   []string{"reference media present: no"},
			absent: []string{"reference images:", "reference media present: yes"},
		},
		{
			name: "audio reference does not make it a visual reference",
			request: map[string]any{
				"prompt": "a leaf", "reference_audio": []any{"https://media.example/a.flac"},
			},
			want:   []string{"reference audio: 1", "reference media present: no"},
			absent: []string{"reference media present: yes"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			message := taskPromptOptimizerUserMessage(tc.request["prompt"].(string), tc.request)
			for _, fragment := range tc.want {
				assert.Contains(t, message, fragment)
			}
			for _, fragment := range tc.absent {
				assert.NotContains(t, message, fragment)
			}
			if _, hasSeconds := tc.request["seconds"]; hasSeconds {
				assert.Contains(t, message, "duration seconds")
			}
		})
	}
}
