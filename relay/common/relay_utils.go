package common

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"

	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
)

var (
	urlForLogPattern       = regexp.MustCompile(`https?://[^\s"'<>]+`)
	bearerCredentialForLog = regexp.MustCompile(`(?i)(\bauthorization\s*:\s*bearer\s+|\bbearer\s+)[^\s,;]+`)
)

type HasPrompt interface {
	GetPrompt() string
}

type HasImage interface {
	HasImage() bool
}

func GetFullRequestURL(baseURL string, requestURL string, channelType int) string {
	fullRequestURL := fmt.Sprintf("%s%s", baseURL, requestURL)

	if strings.HasPrefix(baseURL, "https://gateway.ai.cloudflare.com") {
		switch channelType {
		case constant.ChannelTypeOpenAI:
			fullRequestURL = fmt.Sprintf("%s%s", baseURL, strings.TrimPrefix(requestURL, "/v1"))
		case constant.ChannelTypeAzure:
			fullRequestURL = fmt.Sprintf("%s%s", baseURL, strings.TrimPrefix(requestURL, "/openai/deployments"))
		}
	}
	return fullRequestURL
}

func SanitizeURLForLog(rawURL string) string {
	if rawURL == "" {
		return rawURL
	}

	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}

	changed := false
	if parsedURL.User != nil {
		parsedURL.User = nil
		changed = true
	}
	if parsedURL.Fragment != "" {
		parsedURL.Fragment = ""
		changed = true
	}
	query := parsedURL.Query()
	for key := range query {
		if isSensitiveURLQueryKey(key) {
			query.Set(key, "***masked***")
			changed = true
		}
	}
	if !changed {
		return rawURL
	}

	parsedURL.RawQuery = query.Encode()
	return parsedURL.String()
}

// SanitizeURLsForLog masks credential query parameters in every HTTP URL
// embedded in an error or log message.
func SanitizeURLsForLog(message string) string {
	return urlForLogPattern.ReplaceAllStringFunc(message, SanitizeURLForLog)
}

// SanitizeLogText masks URLs and bearer credentials embedded in diagnostic
// messages before they are persisted or exposed to an administrator.
func SanitizeLogText(message string) string {
	message = SanitizeURLsForLog(message)
	return bearerCredentialForLog.ReplaceAllStringFunc(message, func(match string) string {
		index := strings.Index(strings.ToLower(match), "bearer")
		return match[:index+len("bearer")] + " ***masked***"
	})
}

func isSensitiveURLQueryKey(key string) bool {
	normalized := strings.ToLower(strings.TrimSpace(key))
	switch normalized {
	case "key",
		"api_key",
		"api-key",
		"apikey",
		"x-api-key",
		"access_token",
		"refresh_token",
		"id_token",
		"token",
		"authorization",
		"auth",
		"client_secret",
		"secret",
		"password",
		"passwd",
		"signature",
		"sig",
		"awsaccesskeyid",
		"x-amz-credential",
		"x-amz-security-token",
		"x-amz-signature":
		return true
	}
	return strings.Contains(normalized, "token") ||
		strings.Contains(normalized, "secret") ||
		strings.Contains(normalized, "signature") ||
		strings.Contains(normalized, "credential")
}

func GetAPIVersion(c *gin.Context) string {
	query := c.Request.URL.Query()
	apiVersion := query.Get("api-version")
	if apiVersion == "" {
		apiVersion = c.GetString("api_version")
	}
	return apiVersion
}

func createTaskError(err error, code string, statusCode int, localError bool) *dto.TaskError {
	return &dto.TaskError{
		Code:       code,
		Message:    err.Error(),
		StatusCode: statusCode,
		LocalError: localError,
		Error:      err,
	}
}

func storeTaskRequest(c *gin.Context, info *RelayInfo, action string, requestObj TaskSubmitReq) {
	info.Action = action
	c.Set("task_request", requestObj)
}
func GetTaskRequest(c *gin.Context) (TaskSubmitReq, error) {
	v, exists := c.Get("task_request")
	if !exists {
		return TaskSubmitReq{}, fmt.Errorf("request not found in context")
	}
	req, ok := v.(TaskSubmitReq)
	if !ok {
		return TaskSubmitReq{}, fmt.Errorf("invalid task request type")
	}
	return req, nil
}

func validatePrompt(prompt string) *dto.TaskError {
	if strings.TrimSpace(prompt) == "" {
		return createTaskError(fmt.Errorf("prompt is required"), "invalid_request", http.StatusBadRequest, true)
	}
	return nil
}

// MaxTaskDurationSeconds caps user-supplied video duration. Duration is used
// as a billing multiplier (OtherRatio "seconds"); an unbounded value could
// overflow quota calculation into a negative charge.
const MaxTaskDurationSeconds = 3600

func validateTaskDurationBounds(req TaskSubmitReq) *dto.TaskError {
	seconds := req.Duration
	if req.Seconds != "" {
		compatSeconds, err := strconv.Atoi(req.Seconds)
		if err != nil {
			return createTaskError(fmt.Errorf("seconds must be an integer"), "invalid_seconds", http.StatusBadRequest, true)
		}
		if seconds == 0 {
			seconds = compatSeconds
		}
	}
	if seconds < 0 || seconds > MaxTaskDurationSeconds {
		return createTaskError(fmt.Errorf("seconds must be between 1 and %d", MaxTaskDurationSeconds), "invalid_seconds", http.StatusBadRequest, true)
	}
	return nil
}

func validateMultipartTaskRequest(c *gin.Context, info *RelayInfo, action string) (TaskSubmitReq, error) {
	var req TaskSubmitReq
	if _, err := c.MultipartForm(); err != nil {
		return req, err
	}

	formData := c.Request.PostForm
	req = TaskSubmitReq{
		Prompt:   formData.Get("prompt"),
		Model:    formData.Get("model"),
		Mode:     formData.Get("mode"),
		Image:    formData.Get("image"),
		Size:     formData.Get("size"),
		Metadata: make(map[string]interface{}),
	}

	if durationStr := formData.Get("seconds"); durationStr != "" {
		duration, err := strconv.Atoi(durationStr)
		if err != nil {
			return req, fmt.Errorf("seconds must be an integer")
		}
		req.Duration = duration
	}

	if images := formData["images"]; len(images) > 0 {
		req.Images = images
	}

	for key, values := range formData {
		if len(values) > 0 && !isKnownTaskField(key) {
			if intVal, err := strconv.Atoi(values[0]); err == nil {
				req.Metadata[key] = intVal
			} else if floatVal, err := strconv.ParseFloat(values[0], 64); err == nil {
				req.Metadata[key] = floatVal
			} else {
				req.Metadata[key] = values[0]
			}
		}
	}
	return req, nil
}

func ValidateMultipartDirect(c *gin.Context, info *RelayInfo) *dto.TaskError {
	var prompt string
	var model string
	var seconds int
	var size string
	var hasInputReference bool

	var req TaskSubmitReq
	if err := common.UnmarshalBodyReusable(c, &req); err != nil {
		return createTaskError(err, "invalid_json", http.StatusBadRequest, true)
	}

	model = req.Model
	size = req.Size
	seconds, _ = strconv.Atoi(req.Seconds)
	if seconds == 0 {
		seconds = req.Duration
	}
	if req.InputReference != "" {
		req.Images = []string{req.InputReference}
	} else if len(req.Images) == 0 && strings.TrimSpace(req.Image) != "" {
		// 兼容单图上传
		req.Images = []string{strings.TrimSpace(req.Image)}
	}
	req.NormalizeVideoRequest()
	prompt = req.Prompt

	if strings.TrimSpace(req.Model) == "" {
		return createTaskError(fmt.Errorf("model field is required"), "missing_model", http.StatusBadRequest, true)
	}

	if req.HasImage() {
		hasInputReference = true
	}

	if taskErr := validatePrompt(prompt); taskErr != nil {
		return taskErr
	}

	if taskErr := validateTaskDurationBounds(req); taskErr != nil {
		return taskErr
	}

	action := constant.TaskActionTextGenerate
	if hasInputReference {
		action = constant.TaskActionGenerate
	}
	if strings.HasPrefix(model, "sora-2") {

		if size == "" {
			size = "720x1280"
		}

		if seconds <= 0 {
			seconds = 4
		}

		if model == "sora-2" && !lo.Contains([]string{"720x1280", "1280x720"}, size) {
			return createTaskError(fmt.Errorf("sora-2 size is invalid"), "invalid_size", http.StatusBadRequest, true)
		}
		if model == "sora-2-pro" && !lo.Contains([]string{"720x1280", "1280x720", "1792x1024", "1024x1792"}, size) {
			return createTaskError(fmt.Errorf("sora-2 size is invalid"), "invalid_size", http.StatusBadRequest, true)
		}
		// OtherRatios 已移到 Sora adaptor 的 EstimateBilling 中设置
	}

	storeTaskRequest(c, info, action, req)

	return nil
}

// ValidateVolcengineVideoRequest validates the single public video request
// format used by the unified video channels. It intentionally accepts only
// content-array JSON fields; OpenAI/Sora multipart and flattened media fields
// belong to other task protocols and are not silently translated here.
func ValidateVolcengineVideoRequest(c *gin.Context, info *RelayInfo) *dto.TaskError {
	if !strings.HasPrefix(strings.ToLower(c.GetHeader("Content-Type")), "application/json") {
		return createTaskError(fmt.Errorf("Content-Type must be application/json"), "unsupported_media_type", http.StatusUnsupportedMediaType, true)
	}

	var fields map[string]interface{}
	if err := common.UnmarshalBodyReusable(c, &fields); err != nil {
		return createTaskError(err, "invalid_request", http.StatusBadRequest, true)
	}
	allowedFields := map[string]bool{
		"model":               true,
		"content":             true,
		"duration":            true,
		"ratio":               true,
		"resolution":          true,
		"generate_audio":      true,
		"watermark":           true,
		"guidance_scale":      true,
		"num_inference_steps": true,
		"turbo":               true,
		"lora_preset":         true,
		"lora_strength":       true,
		"sampling":            true,
	}
	for field := range fields {
		if !allowedFields[field] {
			return createTaskError(fmt.Errorf("field %q is not supported by the unified video format", field), "unsupported_parameter", http.StatusBadRequest, true)
		}
		if (field == "num_inference_steps" || field == "turbo" || field == "lora_preset" || field == "lora_strength" || field == "sampling") && info.UpstreamModelName != constant.MiniMaxH3ModelName && info.UpstreamModelName != constant.MiniMaxH3GoldfishModelName {
			return createTaskError(fmt.Errorf("field %q is only supported by MiniMax-H3", field), "unsupported_parameter", http.StatusBadRequest, true)
		}
	}
	if sampling, exists := fields["sampling"]; exists {
		samplingFields, ok := sampling.(map[string]interface{})
		if !ok {
			return createTaskError(fmt.Errorf("sampling must be an object"), "invalid_sampling", http.StatusBadRequest, true)
		}
		for field := range samplingFields {
			if field != "num_inference_steps" && field != "turbo" && field != "momo_face" && field != "momo_face_strength" {
				return createTaskError(fmt.Errorf("sampling.%s is not supported by MiniMax-H3 V2", field), "unsupported_parameter", http.StatusBadRequest, true)
			}
		}
	}

	var req TaskSubmitReq
	if err := common.UnmarshalBodyReusable(c, &req); err != nil {
		return createTaskError(err, "invalid_request", http.StatusBadRequest, true)
	}
	if strings.TrimSpace(req.Model) == "" {
		return createTaskError(fmt.Errorf("model field is required"), "missing_model", http.StatusBadRequest, true)
	}
	if len(req.Content) == 0 {
		return createTaskError(fmt.Errorf("content field is required"), "missing_content", http.StatusBadRequest, true)
	}
	if !req.HasDuration() {
		return createTaskError(fmt.Errorf("duration field is required"), "missing_duration", http.StatusBadRequest, true)
	}
	duration, ok := fields["duration"].(float64)
	if !ok || duration != float64(req.Duration) {
		return createTaskError(fmt.Errorf("duration must be an integer"), "invalid_duration", http.StatusBadRequest, true)
	}
	if req.Duration <= 0 {
		return createTaskError(fmt.Errorf("duration must be between 1 and %d", MaxTaskDurationSeconds), "invalid_duration", http.StatusBadRequest, true)
	}
	if strings.TrimSpace(req.Ratio) == "" {
		return createTaskError(fmt.Errorf("ratio field is required"), "missing_ratio", http.StatusBadRequest, true)
	}
	if strings.TrimSpace(req.Resolution) == "" && info.UpstreamModelName != constant.MiniMaxH3ModelName && info.UpstreamModelName != constant.MiniMaxH3GoldfishModelName {
		return createTaskError(fmt.Errorf("resolution field is required"), "missing_resolution", http.StatusBadRequest, true)
	}
	if taskErr := validateTaskDurationBounds(req); taskErr != nil {
		return taskErr
	}
	if taskErr := validateVolcengineVideoContent(fields["content"]); taskErr != nil {
		return taskErr
	}

	req.NormalizeVideoRequest()

	storeTaskRequest(c, info, constant.TaskActionGenerate, req)
	return nil
}

func validateVolcengineVideoContent(rawContent any) *dto.TaskError {
	content, ok := rawContent.([]interface{})
	if !ok || len(content) == 0 {
		return createTaskError(fmt.Errorf("content must be a non-empty array"), "invalid_content", http.StatusBadRequest, true)
	}

	hasText := false
	for index, rawItem := range content {
		item, ok := rawItem.(map[string]interface{})
		if !ok {
			return createTaskError(fmt.Errorf("content[%d] must be an object", index), "invalid_content", http.StatusBadRequest, true)
		}
		contentType, ok := item["type"].(string)
		if !ok || strings.TrimSpace(contentType) == "" {
			return createTaskError(fmt.Errorf("content[%d].type is required", index), "invalid_content", http.StatusBadRequest, true)
		}

		allowedFields := map[string]bool{"type": true}
		var mediaField string
		switch contentType {
		case "text":
			allowedFields["text"] = true
			text, ok := item["text"].(string)
			if !ok || strings.TrimSpace(text) == "" {
				return createTaskError(fmt.Errorf("content[%d].text must not be empty", index), "invalid_content", http.StatusBadRequest, true)
			}
			hasText = true
		case "image_url":
			mediaField = "image_url"
		case "video_url":
			mediaField = "video_url"
		case "audio_url":
			mediaField = "audio_url"
		default:
			return createTaskError(fmt.Errorf("unsupported content type %q", contentType), "invalid_content", http.StatusBadRequest, true)
		}

		if mediaField != "" {
			allowedFields[mediaField] = true
			allowedFields["role"] = true
			media, ok := item[mediaField].(map[string]interface{})
			if !ok || len(media) != 1 {
				return createTaskError(fmt.Errorf("content[%d].%s must contain only url", index, mediaField), "invalid_content", http.StatusBadRequest, true)
			}
			mediaURL, ok := media["url"].(string)
			if !ok || strings.TrimSpace(mediaURL) == "" {
				return createTaskError(fmt.Errorf("content[%d].%s.url is required", index, mediaField), "invalid_content", http.StatusBadRequest, true)
			}
			if !isAllowedVideoMediaURL(mediaURL) {
				return createTaskError(fmt.Errorf("content[%d].%s.url must be an http(s) URL or Data URI", index, mediaField), "invalid_content", http.StatusBadRequest, true)
			}
			if role, exists := item["role"]; exists {
				roleValue, ok := role.(string)
				if !ok {
					return createTaskError(fmt.Errorf("content[%d].role must be a string", index), "invalid_content", http.StatusBadRequest, true)
				}
				validRole := roleValue == ""
				switch contentType {
				case "image_url":
					validRole = validRole || roleValue == "reference_image" || roleValue == "first_frame" || roleValue == "last_frame"
				case "video_url":
					validRole = validRole || roleValue == "reference_video"
				case "audio_url":
					validRole = validRole || roleValue == "reference_audio"
				}
				if !validRole {
					return createTaskError(fmt.Errorf("content[%d].role %q is invalid for type %q", index, roleValue, contentType), "invalid_content", http.StatusBadRequest, true)
				}
			}
		}

		for field := range item {
			if !allowedFields[field] {
				return createTaskError(fmt.Errorf("field %q is not valid for content type %q", field, contentType), "invalid_content", http.StatusBadRequest, true)
			}
		}
	}
	if !hasText {
		return createTaskError(fmt.Errorf("content must contain a non-empty text item"), "invalid_content", http.StatusBadRequest, true)
	}
	return nil
}

func isAllowedVideoMediaURL(rawURL string) bool {
	value := strings.TrimSpace(rawURL)
	if strings.HasPrefix(strings.ToLower(value), "asset://") {
		return false
	}
	if strings.HasPrefix(strings.ToLower(value), "data:") {
		_, payload, ok := strings.Cut(value, ",")
		return ok && strings.TrimSpace(payload) != ""
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" {
		return false
	}
	return parsed.Scheme == "http" || parsed.Scheme == "https"
}

func isKnownTaskField(field string) bool {
	knownFields := map[string]bool{
		"prompt":           true,
		"model":            true,
		"mode":             true,
		"image":            true,
		"images":           true,
		"size":             true,
		"duration":         true,
		"seconds":          true,
		"resolution":       true,
		"aspect_ratio":     true,
		"ratio":            true,
		"first_frame_url":  true,
		"last_frame_url":   true,
		"reference_images": true,
		"reference_videos": true,
		"reference_audios": true,
		"generate_audio":   true,
		"watermark":        true,
		"seed":             true,
		"input_reference":  true, // Sora 特有字段
	}
	return knownFields[field]
}

func ValidateBasicTaskRequest(c *gin.Context, info *RelayInfo, action string) *dto.TaskError {
	var err error
	contentType := c.GetHeader("Content-Type")
	var req TaskSubmitReq
	if strings.HasPrefix(contentType, "multipart/form-data") {
		req, err = validateMultipartTaskRequest(c, info, action)
		if err != nil {
			return createTaskError(err, "invalid_multipart_form", http.StatusBadRequest, true)
		}
	}
	// 为了metadata字段的兼容性，统一UnmarshalBodyReusable
	if err := common.UnmarshalBodyReusable(c, &req); err != nil {
		return createTaskError(err, "invalid_request", http.StatusBadRequest, true)
	}
	req.NormalizeVideoRequest()

	if taskErr := validatePrompt(req.Prompt); taskErr != nil {
		return taskErr
	}

	if taskErr := validateTaskDurationBounds(req); taskErr != nil {
		return taskErr
	}

	if len(req.Images) == 0 && strings.TrimSpace(req.Image) != "" {
		// 兼容单图上传
		req.Images = []string{req.Image}
	}

	storeTaskRequest(c, info, action, req)
	return nil
}
