package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/system_setting"
)

// maxTaskPromptOptimizerResponseBytes bounds the rewriting response so a
// misbehaving endpoint cannot stream an unbounded body into a task request.
const maxTaskPromptOptimizerResponseBytes = 256 << 10

// maxTaskPromptOptimizerChars bounds the rewritten prompt. The value is well
// above any real H3 prompt and keeps a runaway completion from reaching a
// vendor workflow node.
const maxTaskPromptOptimizerChars = 20000

// defaultTaskPromptOptimizerSystemPrompt asks for the H3 prompt structure the
// video workflows consume. A channel may replace it with its own instruction.
const defaultTaskPromptOptimizerSystemPrompt = `You rewrite video generation requests into a MiniMax H3 prompt.
Output only the finished prompt, with no preamble, explanation or code fence.

Reply in English, but keep every dialogue, lyric and on-screen text line in its original language.

When the request has no reference media, use exactly these three fields in order:
integrated_multimodal_description: [Shot 1] ...
overall_soundscape: ...
non_diegetic_music: ...

When the request has reference media, use exactly these six fields in order:
subject_definitions:
summary:
retention_analysis:
detailed_description:
overall_soundscape:
non_diegetic_music:

Write shot by shot in playback order. Describe what is visible, how the subject moves, how the camera moves and follows, the physical feedback of the action, the lighting, and the synchronized sound. Keep timestamps inside the requested duration and bind every reference picture to the shot it anchors. Preserve the user's identity, wardrobe, blocking, dialogue and reference roles; add concrete detail only when the input or physical continuity supports it. Use N/A for music when none is requested.`

type taskPromptOptimizerChatRequest struct {
	Model    string                           `json:"model"`
	Messages []taskPromptOptimizerChatMessage `json:"messages"`
	Stream   bool                             `json:"stream"`
}

type taskPromptOptimizerChatMessage struct {
	Role string `json:"role"`
	// Content is a plain string for text-only calls, or an OpenAI-compatible
	// content array when reference frames are attached.
	Content any `json:"content"`
}

// TaskPromptOptimizerContentPart is one entry of an OpenAI-compatible
// multimodal content array.
type TaskPromptOptimizerContentPart struct {
	Type     string                           `json:"type"`
	Text     string                           `json:"text,omitempty"`
	ImageURL *TaskPromptOptimizerContentImage `json:"image_url,omitempty"`
}

type TaskPromptOptimizerContentImage struct {
	URL    string `json:"url"`
	Detail string `json:"detail,omitempty"`
}

// NewTaskPromptOptimizerContentImage builds an image part for a URL or data URI.
func NewTaskPromptOptimizerContentImage(url string) *TaskPromptOptimizerContentImage {
	return &TaskPromptOptimizerContentImage{URL: url, Detail: "high"}
}

type taskPromptOptimizerChatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// OptimizeTaskPrompt rewrites the text prompt of a decoded task request in
// place, using the channel's OpenAI-compatible chat endpoint. The caller has
// already decided that the optimizer applies to this request.
//
// Only the top-level "prompt" member is read and written: a task plugin
// decoder has already normalized native request shapes into that field, so the
// optimizer stays independent of any vendor request body and of the parts of
// the request that carry billing quantities.
func OptimizeTaskPrompt(ctx context.Context, optimizer kitdto.TaskPromptOptimizer, proxy string, request map[string]any) error {
	prompt, ok := request["prompt"].(string)
	if !ok || strings.TrimSpace(prompt) == "" {
		return nil
	}
	client, err := GetHttpClientWithProxySettings(proxy, kitdto.ChannelSettings{})
	if err != nil {
		return err
	}
	plainReferenceInput := request["model"] == "h3-nsfw-opt"
	userContent, err := taskPromptOptimizerContentWithOptions(prompt, request, plainReferenceInput)
	if err != nil {
		return err
	}
	if plainReferenceInput {
		optimizer.SystemPrompt += "\n\nFor this request, images are provided in order as <Picture 1>, <Picture 2>, and so on. They are references, not keyframes."
		for _, field := range []struct{ key, label string }{
			{"seconds", "duration in seconds"}, {"aspect_ratio", "aspect ratio"}, {"resolution", "short side pixels"},
		} {
			if value, present := request[field.key]; present {
				optimizer.SystemPrompt += fmt.Sprintf("\n%s: %v", field.label, value)
			}
		}
		for _, field := range []struct{ key, label string }{
			{"reference_video", "reference video count"}, {"reference_videos", "reference video count"}, {"reference_audio", "reference audio count"},
		} {
			if count := jsonArrayLength(request[field.key]); count > 0 {
				optimizer.SystemPrompt += fmt.Sprintf("\n%s: %d (content not provided)", field.label, count)
			}
		}
	}
	if plainReferenceInput {
		optimizer.Model = "deepseek-v4.1-flash-n"
	}
	optimized, err := RequestOptimizedTaskPrompt(ctx, client, optimizer, userContent)
	if plainReferenceInput && (err != nil || !strings.Contains(optimized, "subject_definitions") || !strings.Contains(optimized, "summary")) {
		logger.LogWarn(ctx, common.LogText("task prompt optimizer primary failed or returned missing fields; trying fallback"))
		optimizer.Model = "grok-4.7"
		optimized, err = RequestOptimizedTaskPrompt(ctx, client, optimizer, userContent)
	}
	if err != nil {
		return err
	}
	if plainReferenceInput && (!strings.Contains(optimized, "subject_definitions") || !strings.Contains(optimized, "summary")) {
		return errors.New("prompt optimizer returned missing required fields")
	}
	request["prompt"] = optimized
	logger.LogInfo(ctx, common.LogText("task prompt optimized model=%s prompt_chars=%d optimized_chars=%d", optimizer.Model, utf8.RuneCountInString(prompt), utf8.RuneCountInString(optimized)))
	return nil
}

func taskPromptOptimizerContent(prompt string, request map[string]any) (any, error) {
	return taskPromptOptimizerContentWithOptions(prompt, request, false)
}

func taskPromptOptimizerContentWithOptions(prompt string, request map[string]any, plainReferenceInput bool) (any, error) {
	header := prompt
	if !plainReferenceInput {
		header = taskPromptOptimizerUserMessage(prompt, request)
	}
	var images []string
	switch refs := request["reference_images"].(type) {
	case nil:
	case []string:
		images = refs
	case []any:
		for _, ref := range refs {
			value, ok := ref.(string)
			if !ok {
				return nil, errors.New("reference image must be a URL")
			}
			images = append(images, value)
		}
	default:
		return nil, errors.New("reference images must be an array of URLs")
	}
	if len(images) == 0 {
		return header, nil
	}
	if len(images) > 9 {
		return nil, errors.New("prompt optimizer accepts at most 9 reference images")
	}
	parts := []TaskPromptOptimizerContentPart{{Type: "text", Text: header}}
	for index, image := range images {
		parsed, err := url.Parse(image)
		if err != nil || len(image) > 2048 || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
			return nil, errors.New("reference image must be an http(s) URL")
		}
		if plainReferenceInput && parsed.Scheme == "http" {
			base, baseErr := url.Parse(strings.TrimRight(strings.TrimSpace(system_setting.ServerAddress), "/"))
			secureBase, secureErr := url.Parse(strings.TrimRight(strings.TrimSpace(os.Getenv("H3_OPTIMIZER_MEDIA_HTTPS_ORIGIN")), "/"))
			token, local := strings.CutPrefix(parsed.Path, "/media/uploads/")
			_, validToken := LocalUploadPath(LocalUploadPrefix + token)
			if baseErr == nil && secureErr == nil && base != nil && secureBase != nil && base.Host == parsed.Host && base.Scheme == parsed.Scheme && base.Path == "" && local && validToken == nil && parsed.RawQuery == "" && parsed.Fragment == "" && secureBase.Scheme == "https" && secureBase.Host != "" && secureBase.User == nil && secureBase.Path == "" && secureBase.RawQuery == "" && secureBase.Fragment == "" {
				image = secureBase.String() + parsed.Path
			}
		}
		if !plainReferenceInput {
			parts = append(parts, TaskPromptOptimizerContentPart{Type: "text", Text: fmt.Sprintf("<Picture %d> (reference_image):", index+1)})
		}
		parts = append(parts, TaskPromptOptimizerContentPart{Type: "image_url", ImageURL: NewTaskPromptOptimizerContentImage(image)})
	}
	return parts, nil
}

// taskPromptOptimizerUserMessage hands the model the prompt together with the
// hard constraints of the target video, which the prompt text alone does not
// carry.
func taskPromptOptimizerUserMessage(prompt string, request map[string]any) string {
	var builder strings.Builder
	builder.WriteString("User prompt:\n")
	builder.WriteString(prompt)
	builder.WriteString("\n\nTarget video constraints:")
	for _, field := range []struct{ key, label string }{
		{"seconds", "duration seconds"},
		{"aspect_ratio", "aspect ratio"},
		{"resolution", "short side pixels"},
	} {
		if value, present := request[field.key]; present {
			builder.WriteString(fmt.Sprintf("\n- %s: %v", field.label, value))
		}
	}
	// Reference media decides the prompt structure: frames and references use
	// different H3 field sets. A decoded plugin request holds these as []any
	// (a JS array), not []string, so count by element rather than by Go type.
	for _, field := range []struct{ key, label string }{
		{"reference_images", "reference images"},
		{"reference_audio", "reference audio"},
		{"reference_video", "reference videos"},
		{"reference_videos", "reference videos"},
	} {
		if count := jsonArrayLength(request[field.key]); count > 0 {
			builder.WriteString(fmt.Sprintf("\n- %s: %d", field.label, count))
		}
	}
	hasVisualReference := jsonArrayLength(request["reference_images"]) > 0 ||
		jsonArrayLength(request["reference_video"]) > 0 ||
		jsonArrayLength(request["reference_videos"]) > 0
	if hasVisualReference {
		builder.WriteString("\n- reference media present: yes (a reference image or video is attached; use the reference field set, not the text-only one)")
	} else {
		builder.WriteString("\n- reference media present: no (text-only)")
	}
	return builder.String()
}

// jsonArrayLength counts the elements of a JSON array regardless of how it was
// decoded: a task plugin hook returns []any, while an internal caller may build
// []string. A non-array (or nil) counts as zero.
func jsonArrayLength(value any) int {
	switch values := value.(type) {
	case []any:
		return len(values)
	case []string:
		return len(values)
	case string:
		if strings.TrimSpace(values) == "" {
			return 0
		}
		return 1
	default:
		return 0
	}
}

// RequestOptimizedTaskPrompt rewrites a prompt with the configured optimizer.
// userContent is a plain string for text-only input, or a content-part array
// that carries reference frames alongside their timestamps.
func RequestOptimizedTaskPrompt(ctx context.Context, client *http.Client, optimizer kitdto.TaskPromptOptimizer, userContent any) (string, error) {
	requestContext, cancel := context.WithTimeout(ctx, optimizer.Timeout())
	defer cancel()
	if strings.EqualFold(strings.TrimSpace(optimizer.Model), "deepseek-v4.1-flash-n") && strings.TrimSpace(os.Getenv("H3_OPTIMIZER_WIRO_CHANNEL_ID")) != "" {
		return requestWiroTaskPrompt(requestContext, client, optimizer, userContent)
	}
	if strings.EqualFold(strings.TrimSpace(optimizer.Model), "deepseek-v4.1-flash") {
		parts, ok := userContent.([]TaskPromptOptimizerContentPart)
		if ok {
			parts = append([]TaskPromptOptimizerContentPart(nil), parts...)
			imageIndex := 0
			for i := range parts {
				if parts[i].ImageURL == nil {
					continue
				}
				imageIndex++
				if strings.HasPrefix(parts[i].ImageURL.URL, "data:") {
					continue
				}
				image, err := taskPromptOptimizerImageDataURL(requestContext, parts[i].ImageURL.URL)
				if err != nil {
					return "", fmt.Errorf("prompt optimizer reference image #%d: %w", imageIndex, err)
				}
				copy := *parts[i].ImageURL
				copy.URL = image
				parts[i].ImageURL = &copy
			}
			userContent = parts
		}
	}
	systemPrompt := strings.TrimSpace(optimizer.SystemPrompt)
	if systemPrompt == "" {
		systemPrompt = defaultTaskPromptOptimizerSystemPrompt
	}
	payload, err := common.Marshal(taskPromptOptimizerChatRequest{
		Model: optimizer.Model,
		Messages: []taskPromptOptimizerChatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userContent},
		},
	})
	if err != nil {
		return "", err
	}
	url := strings.TrimSuffix(strings.TrimSpace(optimizer.BaseURL), "/") + "/chat/completions"
	httpRequest, err := http.NewRequestWithContext(requestContext, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Accept", "application/json")
	httpRequest.Header.Set("Authorization", "Bearer "+strings.TrimSpace(optimizer.APIKey))
	response, err := client.Do(httpRequest)
	if err != nil {
		return "", fmt.Errorf("prompt optimizer request failed: %w", err)
	}
	defer response.Body.Close()
	body, readErr := io.ReadAll(io.LimitReader(response.Body, maxTaskPromptOptimizerResponseBytes+1))
	if readErr != nil {
		return "", fmt.Errorf("prompt optimizer response unreadable: %w", readErr)
	}
	if len(body) > maxTaskPromptOptimizerResponseBytes {
		return "", fmt.Errorf("prompt optimizer response exceeds %d bytes", maxTaskPromptOptimizerResponseBytes)
	}
	var parsed taskPromptOptimizerChatResponse
	if err = common.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("prompt optimizer returned a non-JSON response (HTTP %d)", response.StatusCode)
	}
	if response.StatusCode != http.StatusOK {
		detail := response.Status
		if parsed.Error != nil && strings.TrimSpace(parsed.Error.Message) != "" {
			detail = strings.TrimSpace(parsed.Error.Message)
		}
		return "", fmt.Errorf("prompt optimizer failed: %s", detail)
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("prompt optimizer returned no completion")
	}
	optimized := unwrapOptimizedPrompt(parsed.Choices[0].Message.Content)
	if optimized == "" {
		return "", errors.New("prompt optimizer returned an empty prompt")
	}
	if utf8.RuneCountInString(optimized) > maxTaskPromptOptimizerChars {
		return "", fmt.Errorf("prompt optimizer returned more than %d characters", maxTaskPromptOptimizerChars)
	}
	return optimized, nil
}

// taskPromptOptimizerImageDataURL fetches user-supplied URLs through the
// protected client: this DeepSeek route accepts image bytes, not image URLs.
func taskPromptOptimizerImageDataURL(ctx context.Context, imageURL string) (string, error) {
	parsed, err := url.Parse(imageURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return "", errors.New("invalid image URL")
	}
	if err := ValidateSSRFProtectedFetchURL(imageURL); err != nil {
		return "", errors.New("image URL is not allowed")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL, nil)
	if err != nil {
		return "", errors.New("invalid image URL")
	}
	resp, err := GetSSRFProtectedHTTPClient().Do(req)
	if err != nil {
		return "", errors.New("image download failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("image download returned HTTP %d", resp.StatusCode)
	}
	const maxImageBytes = 20 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes+1))
	if err != nil || len(body) == 0 || len(body) > maxImageBytes {
		return "", errors.New("image is empty, unreadable, or exceeds 20 MB")
	}
	contentType := http.DetectContentType(body)
	if !strings.HasPrefix(contentType, "image/") {
		return "", errors.New("reference is not a supported image")
	}
	return "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(body), nil
}

// unwrapOptimizedPrompt drops a Markdown fence and surrounding whitespace that
// some models add even when asked for plain text.
func unwrapOptimizedPrompt(value string) string {
	trimmed := strings.TrimSpace(value)
	opening, after, found := strings.Cut(trimmed, "\n")
	if !found || !strings.HasPrefix(opening, "```") {
		return trimmed
	}
	closing := strings.LastIndex(after, "```")
	if closing < 0 {
		return trimmed
	}
	return strings.TrimSpace(after[:closing])
}
