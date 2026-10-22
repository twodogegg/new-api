package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTaskPromptOptimizerReplacesOnlyThePrompt(t *testing.T) {
	var received taskPromptOptimizerChatRequest
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/v1/chat/completions", r.URL.Path)
		require.Equal(t, "Bearer optimizer-key", r.Header.Get("Authorization"))
		require.NoError(t, json.NewDecoder(r.Body).Decode(&received))
		fenced := "```text\nintegrated_multimodal_description: [Shot 1] rewritten\noverall_soundscape: waves\nnon_diegetic_music: N/A\n```"
		payload, err := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": fenced}}}})
		require.NoError(t, err)
		_, _ = w.Write(payload)
	}))
	defer upstream.Close()

	optimizer := kitdto.TaskPromptOptimizer{
		Enabled: true, Models: []string{"minimax-h3"}, BaseURL: upstream.URL + "/v1/", APIKey: "optimizer-key", Model: "deepseek-v4.1-flash",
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

	assert.Equal(t, "deepseek-v4.1-flash", received.Model)
	require.Len(t, received.Messages, 2)
	assert.Equal(t, "system", received.Messages[0].Role)
	assert.Contains(t, received.Messages[0].Content, "non_diegetic_music")
	assert.Contains(t, received.Messages[1].Content, "海边散步")
	assert.Contains(t, received.Messages[1].Content, "reference images: 1")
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
