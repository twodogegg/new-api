package controller

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// respondPromptOptimizeError writes the OpenAI error envelope every relay
// endpoint uses, so an SDK client parses this endpoint the same way.
func respondPromptOptimizeError(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{
		"error": gin.H{
			"message": common.MessageWithRequestId(message, c.GetString(common.RequestIdKey)),
			"type":    "new_api_error",
		},
	})
}

// promptOptimizeRequest is the body of POST /v1/prompts/optimize. It carries
// the same media fields as the unified video API so a caller can optimize the
// prompt it is about to submit without restating them.
type promptOptimizeRequest struct {
	Model string `json:"model"`
	// Prompt is the caller's text. An H3 native "content" array is also
	// accepted, in which case its text items supply the prompt.
	Prompt string `json:"prompt"`
	// Content accepts the H3 native shape so the endpoint mirrors what
	// POST /v1/videos accepts.
	Content         []promptOptimizeContent `json:"content"`
	Seconds         *int                    `json:"seconds"`
	Duration        *int                    `json:"duration"`
	AspectRatio     string                  `json:"aspect_ratio"`
	Ratio           string                  `json:"ratio"`
	Resolution      string                  `json:"resolution"`
	ReferenceImages []string                `json:"reference_images"`
	ReferenceAudio  []string                `json:"reference_audio"`
	ReferenceVideo  string                  `json:"reference_video"`
	ReferenceVideos []string                `json:"reference_videos"`
}

type promptOptimizeContent struct {
	Type     string `json:"type"`
	Text     string `json:"text"`
	Role     string `json:"role"`
	ImageURL *struct {
		URL string `json:"url"`
	} `json:"image_url"`
	VideoURL *struct {
		URL string `json:"url"`
	} `json:"video_url"`
	AudioURL *struct {
		URL string `json:"url"`
	} `json:"audio_url"`
}

// promptOptimizeResponse returns the rewritten prompt together with what the
// optimizer actually saw, so a caller can tell whether its media was read.
type promptOptimizeResponse struct {
	Prompt         string `json:"prompt"`
	OriginalPrompt string `json:"original_prompt"`
	Model          string `json:"model"`
	OptimizerModel string `json:"optimizer_model"`
	Reference      struct {
		Images int `json:"images"`
		// Videos is the number of reference videos that were sampled into
		// frames. VideoFrames is how many frames reached the model.
		Videos      int `json:"videos"`
		VideoFrames int `json:"video_frames"`
		// Audio counts reference audio. Audio content is not analyzed: the
		// optimizer only learns that a track exists.
		Audio int `json:"audio"`
	} `json:"reference"`
}

// OptimizePromptHandler rewrites a prompt without creating a video task.
// Media handling differs per kind: images pass through to the model as URLs,
// reference videos are sampled into frames because the model cannot read a
// video URL, and reference audio is only counted.
func OptimizePromptHandler(c *gin.Context) {
	var request promptOptimizeRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		respondPromptOptimizeError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	modelName := strings.TrimSpace(request.Model)
	if modelName == "" {
		respondPromptOptimizeError(c, http.StatusBadRequest, "model is required")
		return
	}

	prompt, images, audio, videos, err := normalizePromptOptimizeMedia(request)
	if err != nil {
		respondPromptOptimizeError(c, http.StatusBadRequest, err.Error())
		return
	}
	if prompt == "" {
		respondPromptOptimizeError(c, http.StatusBadRequest, "prompt is required")
		return
	}

	optimizer, err := resolvePromptOptimizer(c, modelName)
	if err != nil {
		respondPromptOptimizeError(c, http.StatusBadRequest, err.Error())
		return
	}

	seconds := promptOptimizeSeconds(request)
	userContent, frameCount, err := buildPromptOptimizeContent(c, optimizer, prompt, seconds, request, images, audio, videos)
	if err != nil {
		respondPromptOptimizeError(c, http.StatusBadRequest, err.Error())
		return
	}

	client, err := service.GetHttpClientWithProxySettings(optimizer.Proxy, kitdto.ChannelSettings{})
	if err != nil {
		respondPromptOptimizeError(c, http.StatusInternalServerError, "Cannot prepare the optimizer request")
		return
	}
	optimized, err := service.RequestOptimizedTaskPrompt(c.Request.Context(), client, optimizer.Settings, userContent)
	if err != nil {
		logger.LogWarn(c, common.LogText("prompt_optimize model=%s failed: %s", modelName, err.Error()))
		respondPromptOptimizeError(c, http.StatusBadGateway, err.Error())
		return
	}

	response := promptOptimizeResponse{Prompt: optimized, OriginalPrompt: prompt, Model: modelName, OptimizerModel: optimizer.Settings.Model}
	response.Reference.Images = len(images)
	response.Reference.Videos = len(videos)
	response.Reference.VideoFrames = frameCount
	response.Reference.Audio = len(audio)
	c.JSON(http.StatusOK, response)
}

// resolvedPromptOptimizer is the optimizer configuration a channel supplies,
// together with the proxy that channel uses for outbound calls.
type resolvedPromptOptimizer struct {
	Settings kitdto.TaskPromptOptimizer
	Proxy    string
}

// resolvePromptOptimizer finds an enabled optimizer for the model. Candidates
// come from the caller's group first, so a model that exists in several groups
// uses the group's own channel configuration.
func resolvePromptOptimizer(c *gin.Context, modelName string) (resolvedPromptOptimizer, error) {
	group := common.GetContextKeyString(c, constant.ContextKeyUsingGroup)
	if strings.TrimSpace(group) == "" {
		group = common.GetContextKeyString(c, constant.ContextKeyUserGroup)
	}
	channel, err := model.GetChannel(group, modelName, 0, nil)
	if err != nil {
		return resolvedPromptOptimizer{}, errors.New("Cannot resolve a channel for this model")
	}
	if channel == nil {
		return resolvedPromptOptimizer{}, fmt.Errorf("model %s is not served in group %s", modelName, group)
	}
	settings := channel.GetSetting()
	optimizer := settings.TaskPromptOptimizer
	if optimizer == nil || !optimizer.Enabled {
		return resolvedPromptOptimizer{}, fmt.Errorf("model %s has no prompt optimizer configured", modelName)
	}
	if !optimizer.AppliesTo(modelName) {
		return resolvedPromptOptimizer{}, fmt.Errorf("model %s is not in the optimizer's model list", modelName)
	}
	if err = optimizer.Validate(); err != nil {
		return resolvedPromptOptimizer{}, err
	}
	return resolvedPromptOptimizer{Settings: *optimizer, Proxy: settings.Proxy}, nil
}

// normalizePromptOptimizeMedia flattens both request shapes into one prompt and
// three media lists, then bounds the counts to the H3 reference limits.
func normalizePromptOptimizeMedia(request promptOptimizeRequest) (string, []string, []string, []string, error) {
	prompt := strings.TrimSpace(request.Prompt)
	images := append([]string(nil), request.ReferenceImages...)
	audio := append([]string(nil), request.ReferenceAudio...)
	videos := append([]string(nil), request.ReferenceVideos...)
	if request.ReferenceVideo != "" {
		videos = append(videos, request.ReferenceVideo)
	}
	if len(request.Content) > 0 {
		var texts []string
		for _, item := range request.Content {
			switch item.Type {
			case "text":
				if value := strings.TrimSpace(item.Text); value != "" {
					texts = append(texts, value)
				}
			case "image_url":
				if item.ImageURL != nil && item.ImageURL.URL != "" {
					images = append(images, item.ImageURL.URL)
				}
			case "video_url":
				if item.VideoURL != nil && item.VideoURL.URL != "" {
					videos = append(videos, item.VideoURL.URL)
				}
			case "audio_url":
				if item.AudioURL != nil && item.AudioURL.URL != "" {
					audio = append(audio, item.AudioURL.URL)
				}
			}
		}
		if joined := strings.Join(texts, "\n"); joined != "" {
			if prompt != "" && prompt != joined {
				return "", nil, nil, nil, errors.New("use prompt or content text, not both")
			}
			prompt = joined
		}
	}
	if len(images) > 9 {
		return "", nil, nil, nil, errors.New("reference_images accepts at most 9 URLs")
	}
	if len(videos) > 3 {
		return "", nil, nil, nil, errors.New("reference_videos accepts at most 3 URLs")
	}
	if len(audio) > 3 {
		return "", nil, nil, nil, errors.New("reference_audio accepts at most 3 URLs")
	}
	for _, url := range append(append(append([]string{}, images...), videos...), audio...) {
		if !isPublicHTTPURL(url) {
			return "", nil, nil, nil, errors.New("reference media must be public http(s) URLs")
		}
	}
	return prompt, images, audio, videos, nil
}

func isPublicHTTPURL(value string) bool {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) > 2048 {
		return false
	}
	return strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://")
}

func promptOptimizeSeconds(request promptOptimizeRequest) int {
	if request.Seconds != nil {
		return *request.Seconds
	}
	if request.Duration != nil {
		return *request.Duration
	}
	return 0
}

// buildPromptOptimizeContent assembles the user message. A text-only request
// stays a plain string; once any media is present the message becomes an
// OpenAI-compatible content array, with each sampled frame preceded by its
// timestamp so the model can tie what it sees to a moment in the reference.
func buildPromptOptimizeContent(
	c *gin.Context,
	optimizer resolvedPromptOptimizer,
	prompt string,
	seconds int,
	request promptOptimizeRequest,
	images []string,
	audio []string,
	videos []string,
) (any, int, error) {
	var parts []service.TaskPromptOptimizerContentPart
	header := buildPromptOptimizeHeader(prompt, seconds, request, len(images), len(videos), len(audio))

	for index, url := range images {
		parts = append(parts, service.TaskPromptOptimizerContentPart{
			Type: "text", Text: fmt.Sprintf("<Picture %d> (reference_image):", index+1),
		})
		image := *service.NewTaskPromptOptimizerContentImage(url)
		parts = append(parts, service.TaskPromptOptimizerContentPart{Type: "image_url", ImageURL: &image})
	}

	client, err := service.GetHttpClientWithProxySettings(optimizer.Proxy, kitdto.ChannelSettings{})
	if err != nil {
		return nil, 0, errors.New("Cannot prepare the reference video download")
	}
	frameCount := 0
	for index, url := range videos {
		sampled, sampleErr := service.ReferenceVideoFrames(c.Request.Context(), client, url, index+1)
		if sampleErr != nil {
			return nil, 0, sampleErr
		}
		parts = append(parts, service.TaskPromptOptimizerContentPart{
			Type: "text",
			Text: fmt.Sprintf(
				"<Video %d> is a %.3f second reference video. The following are frames sampled in playback order, from automatic scene-change detection (%v seconds). They are the source video's timeline, not the target video's; arrange the output inside the requested duration. Do not claim motion or sound that the frames do not show.",
				index+1, sampled.Duration, sampled.Cuts,
			),
		})
		for _, frame := range sampled.Frames {
			parts = append(parts, service.TaskPromptOptimizerContentPart{
				Type: "text", Text: fmt.Sprintf("<Video %d> at %.3f s:", index+1, frame.Seconds),
			})
			image := *service.NewTaskPromptOptimizerContentImage(frame.DataURL)
			parts = append(parts, service.TaskPromptOptimizerContentPart{Type: "image_url", ImageURL: &image})
			frameCount++
		}
		if !sampled.HasAudio {
			continue
		}
		parts = append(parts, service.TaskPromptOptimizerContentPart{
			Type: "text",
			Text: fmt.Sprintf("<Video %d> carries an audio track. Its speech was not transcribed; do not invent dialogue or copy the original track.", index+1),
		})
	}

	for index := range audio {
		parts = append(parts, service.TaskPromptOptimizerContentPart{
			Type: "text",
			Text: fmt.Sprintf("<Audio %d> is a separate reference audio track. Its content was not analyzed: do not describe its timbre, music, or environment, and do not copy it.", index+1),
		})
	}

	if len(parts) == 0 {
		return header, 0, nil
	}
	message := make([]service.TaskPromptOptimizerContentPart, 0, len(parts)+1)
	message = append(message, service.TaskPromptOptimizerContentPart{Type: "text", Text: header})
	message = append(message, parts...)
	return message, frameCount, nil
}

func buildPromptOptimizeHeader(prompt string, seconds int, request promptOptimizeRequest, images, videos, audio int) string {
	var builder strings.Builder
	builder.WriteString("User prompt:\n")
	builder.WriteString(prompt)
	builder.WriteString("\n\nTarget video constraints:")
	if seconds > 0 {
		builder.WriteString(fmt.Sprintf("\n- duration seconds: %d", seconds))
	}
	ratio := request.AspectRatio
	if ratio == "" {
		ratio = request.Ratio
	}
	if ratio != "" {
		builder.WriteString("\n- aspect ratio: " + ratio)
	}
	if request.Resolution != "" {
		builder.WriteString("\n- short side pixels: " + request.Resolution)
	}
	if images > 0 {
		builder.WriteString(fmt.Sprintf("\n- reference images: %d", images))
	}
	if videos > 0 {
		builder.WriteString(fmt.Sprintf("\n- reference videos: %d", videos))
	}
	if audio > 0 {
		builder.WriteString(fmt.Sprintf("\n- reference audio: %d", audio))
	}
	if images > 0 || videos > 0 {
		builder.WriteString("\n- reference media present: yes (a reference image or video is attached; use the reference field set, not the text-only one)")
	} else {
		builder.WriteString("\n- reference media present: no (text-only)")
	}
	return builder.String()
}
