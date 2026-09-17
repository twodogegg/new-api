package hailuov2

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	taskdto "github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay/channel"
	"github.com/QuantumNous/new-api/relay/channel/task/taskcommon"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

const (
	ModelName                = constant.MiniMaxH3ModelName
	GoldfishModelName        = constant.MiniMaxH3GoldfishModelName
	defaultBaseURL           = "https://api.minimaxi.com"
	legacyBaseURL            = "https://api.minimax.chat"
	extraImagePrice          = 0.04
	freeInputImages          = 5
	minVideoDuration         = 4
	maxVideoDuration         = 15
	maxReferenceInputSeconds = 15
	defaultResolution        = "384P"
	minInferenceSteps        = 1
	maxInferenceSteps        = 100
	turboDefaultSteps        = 4
)

type TaskAdaptor struct {
	taskcommon.BaseBilling
	apiKey  string
	baseURL string
}

func (a *TaskAdaptor) Init(info *relaycommon.RelayInfo) {
	a.apiKey = info.ApiKey
	a.baseURL = normalizeBaseURL(info.ChannelBaseUrl)
}

func (a *TaskAdaptor) ValidateRequestAndSetAction(c *gin.Context, info *relaycommon.RelayInfo) *taskdto.TaskError {
	if info.Action == constant.TaskActionSecondSampling {
		if info.OriginTaskID == "" {
			return service.TaskErrorWrapperLocal(fmt.Errorf("origin task is required"), "task_not_exist", http.StatusBadRequest)
		}
		return nil
	}
	if taskErr := relaycommon.ValidateVolcengineVideoRequest(c, info); taskErr != nil {
		return taskErr
	}
	req, err := relaycommon.GetTaskRequest(c)
	if err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	if !constant.IsMiniMaxH3FamilyModel(info.UpstreamModelName) {
		return service.TaskErrorWrapperLocal(fmt.Errorf("MiniMax H3 does not support model %q", info.UpstreamModelName), "unsupported_model", http.StatusBadRequest)
	}
	if req.GenerateAudio != nil || req.Seed != nil || req.GuidanceScale != nil {
		return service.TaskErrorWrapperLocal(fmt.Errorf("MiniMax H3 does not support generate_audio, seed, or guidance_scale"), "unsupported_parameter", http.StatusBadRequest)
	}
	if req.Sampling != nil {
		if req.Sampling.NumInferenceSteps != nil {
			if req.NumInferenceSteps != nil && *req.NumInferenceSteps != *req.Sampling.NumInferenceSteps {
				return service.TaskErrorWrapperLocal(fmt.Errorf("num_inference_steps conflicts with sampling.num_inference_steps"), "invalid_sampling", http.StatusBadRequest)
			}
			req.NumInferenceSteps = req.Sampling.NumInferenceSteps
		}
		if req.Sampling.Turbo != nil {
			if req.Turbo != nil && *req.Turbo != *req.Sampling.Turbo {
				return service.TaskErrorWrapperLocal(fmt.Errorf("turbo conflicts with sampling.turbo"), "invalid_sampling", http.StatusBadRequest)
			}
			req.Turbo = req.Sampling.Turbo
		}
		if req.Sampling.MomoFace != nil && *req.Sampling.MomoFace {
			if req.LoraPreset != "" && req.LoraPreset != "momo_face" {
				return service.TaskErrorWrapperLocal(fmt.Errorf("lora_preset conflicts with sampling.momo_face"), "invalid_sampling", http.StatusBadRequest)
			}
			req.LoraPreset = "momo_face"
		}
		if req.Sampling.MomoFaceStrength != nil {
			if req.LoraStrength != nil && *req.LoraStrength != *req.Sampling.MomoFaceStrength {
				return service.TaskErrorWrapperLocal(fmt.Errorf("lora_strength conflicts with sampling.momo_face_strength"), "invalid_sampling", http.StatusBadRequest)
			}
			req.LoraStrength = req.Sampling.MomoFaceStrength
		}
	}
	if req.LoraStrength != nil && (*req.LoraStrength < 0 || *req.LoraStrength > 2) {
		return service.TaskErrorWrapperLocal(fmt.Errorf("lora_strength must be between 0 and 2"), "invalid_lora_strength", http.StatusBadRequest)
	}
	if req.LoraPreset != "" && req.LoraPreset != "none" && req.LoraPreset != "momo_face" && req.LoraPreset != "aftermidnight" && req.LoraPreset != "hearmeman_hmcumshot" {
		return service.TaskErrorWrapperLocal(fmt.Errorf("unsupported lora_preset %q", req.LoraPreset), "invalid_lora_preset", http.StatusBadRequest)
	}
	if req.Resolution == "" {
		req.Resolution = defaultResolution
	}
	upstreamRequest := buildVideoRequest(req, info.UpstreamModelName)
	if code, err := validateVideoRequest(&upstreamRequest); err != nil {
		return service.TaskErrorWrapperLocal(err, code, http.StatusBadRequest)
	}
	if info.UpstreamModelName == GoldfishModelName {
		if code, err := validateGoldfishRequest(&upstreamRequest); err != nil {
			return service.TaskErrorWrapperLocal(err, code, http.StatusBadRequest)
		}
	}

	info.Action = constant.TaskActionGenerate
	c.Set("task_request", req)
	return nil
}

func buildVideoRequest(req relaycommon.TaskSubmitReq, modelName string) VideoRequest {
	content := make([]ContentItem, 0, len(req.Content))
	for _, item := range req.Content {
		upstreamItem := ContentItem{Type: item.Type}
		if item.Text != "" {
			text := item.Text
			upstreamItem.Text = &text
		}
		if item.Role != "" {
			role := item.Role
			upstreamItem.Role = &role
		}
		switch item.Type {
		case "image_url":
			if item.ImageURL != nil {
				upstreamItem.ImageURL = &URLValue{URL: item.ImageURL.URL}
			}
		case "video_url":
			if item.VideoURL != nil {
				upstreamItem.VideoURL = &URLValue{URL: item.VideoURL.URL}
			}
		case "audio_url":
			if item.AudioURL != nil {
				upstreamItem.AudioURL = &URLValue{URL: item.AudioURL.URL}
			}
		}
		content = append(content, upstreamItem)
	}
	resolution := req.Resolution
	if resolution == "" {
		resolution = defaultResolution
	}
	ratio := req.Ratio
	watermark := false
	if req.Watermark != nil {
		watermark = *req.Watermark
	}
	steps := req.NumInferenceSteps
	if req.Turbo != nil && *req.Turbo && steps == nil {
		steps = common.GetPointer(turboDefaultSteps)
	}
	return VideoRequest{
		Model:             modelName,
		Content:           content,
		Resolution:        resolution,
		Duration:          req.DurationSeconds(),
		Ratio:             &ratio,
		NumInferenceSteps: steps,
		Turbo:             req.Turbo,
		LoraPreset:        req.LoraPreset,
		LoraStrength:      req.LoraStrength,
		AIGCWatermark:     &watermark,
	}
}

func validateVideoRequest(req *VideoRequest) (string, error) {
	maxAllowedDuration := min(maxVideoDuration, relaycommon.MaxTaskDurationSeconds)
	if req.Duration < minVideoDuration || req.Duration > maxAllowedDuration {
		return "invalid_duration", fmt.Errorf("duration must be between %d and %d", minVideoDuration, maxAllowedDuration)
	}
	if req.Resolution != "384P" && req.Resolution != "480P" && req.Resolution != "768P" {
		return "invalid_resolution", fmt.Errorf("resolution must be 384P, 480P, or 768P")
	}
	if req.CallbackURL != nil {
		return "unsupported_callback_url", fmt.Errorf("callback_url is not supported")
	}
	if req.AIGCWatermark != nil && *req.AIGCWatermark {
		return "unsupported_parameter", fmt.Errorf("MiniMax H3 only supports aigc_watermark=false")
	}
	if req.NumInferenceSteps != nil && (*req.NumInferenceSteps < minInferenceSteps || *req.NumInferenceSteps > maxInferenceSteps) {
		return "invalid_num_inference_steps", fmt.Errorf("num_inference_steps must be between %d and %d", minInferenceSteps, maxInferenceSteps)
	}
	validRatios := map[string]bool{
		"adaptive": true, "21:9": true, "16:9": true, "4:3": true,
		"1:1": true, "3:4": true, "9:16": true,
	}
	ratio := ""
	if req.Ratio != nil {
		ratio = *req.Ratio
	}
	if ratio != "" && !validRatios[ratio] {
		return "invalid_ratio", fmt.Errorf("unsupported ratio")
	}

	hasPrompt := false
	hasFrame := false
	hasReferenceImage := false
	hasReferenceVideo := false
	hasReferenceAudio := false
	firstFrames := 0
	lastFrames := 0
	referenceImages := 0
	referenceVideos := 0
	referenceAudios := 0

	for _, item := range req.Content {
		role := ""
		if item.Role != nil {
			role = *item.Role
		}
		switch item.Type {
		case "text":
			if item.Text == nil || strings.TrimSpace(*item.Text) == "" {
				continue
			}
			hasPrompt = true
		case "image_url":
			if item.ImageURL == nil || strings.TrimSpace(item.ImageURL.URL) == "" {
				return "invalid_content", fmt.Errorf("image_url is required")
			}
			switch role {
			case "", "first_frame":
				hasFrame = true
				firstFrames++
			case "last_frame":
				hasFrame = true
				lastFrames++
			case "reference_image":
				hasReferenceImage = true
				referenceImages++
			default:
				return "invalid_content", fmt.Errorf("invalid image role")
			}
		case "video_url":
			if item.VideoURL == nil || strings.TrimSpace(item.VideoURL.URL) == "" || role != "reference_video" {
				return "invalid_content", fmt.Errorf("invalid reference video")
			}
			hasReferenceVideo = true
			referenceVideos++
		case "audio_url":
			if item.AudioURL == nil || strings.TrimSpace(item.AudioURL.URL) == "" || role != "reference_audio" {
				return "invalid_content", fmt.Errorf("invalid reference audio")
			}
			hasReferenceAudio = true
			referenceAudios++
		default:
			return "invalid_content", fmt.Errorf("unsupported content type")
		}
	}

	if !hasPrompt {
		return "invalid_content", fmt.Errorf("content must include a non-empty text item")
	}
	if firstFrames > 1 || lastFrames > 1 || referenceImages > 9 || referenceVideos > 3 || referenceAudios > 3 {
		return "invalid_content", fmt.Errorf("content exceeds media count limits")
	}
	hasReference := hasReferenceImage || hasReferenceVideo || hasReferenceAudio
	if hasFrame && hasReference {
		return "invalid_content", fmt.Errorf("frame and reference inputs are mutually exclusive")
	}
	if hasReferenceAudio && !hasReferenceImage && !hasReferenceVideo {
		return "invalid_content", fmt.Errorf("reference audio requires a reference image or video")
	}
	if !hasFrame && !hasReference && (ratio == "" || ratio == "adaptive") {
		return "invalid_ratio", fmt.Errorf("text generation requires a non-adaptive ratio")
	}
	if hasFrame && ratio != "adaptive" {
		return "invalid_ratio", fmt.Errorf("first_frame and last_frame generation requires ratio adaptive")
	}
	if req.Turbo != nil && *req.Turbo {
		if req.NumInferenceSteps == nil || *req.NumInferenceSteps != turboDefaultSteps {
			return "invalid_turbo", fmt.Errorf("turbo requires num_inference_steps to be %d", turboDefaultSteps)
		}
	}
	return "", nil
}

// validateGoldfishRequest enforces the ref2va-only contract for h3-goldfish:
// reference media is required, first/last frames and text-only requests are rejected.
func validateGoldfishRequest(req *VideoRequest) (string, error) {
	hasFrame := false
	hasReference := false
	for _, item := range req.Content {
		role := ""
		if item.Role != nil {
			role = *item.Role
		}
		switch item.Type {
		case "image_url":
			switch role {
			case "first_frame", "last_frame":
				hasFrame = true
			case "reference_image":
				hasReference = true
			}
		case "video_url", "audio_url":
			hasReference = true
		}
	}
	if hasFrame {
		return "invalid_content", fmt.Errorf("h3-goldfish does not support first_frame or last_frame, use reference inputs")
	}
	if !hasReference {
		return "invalid_content", fmt.Errorf("h3-goldfish requires at least one reference image, video, or audio input")
	}
	return "", nil
}

func (a *TaskAdaptor) BuildRequestURL(info *relaycommon.RelayInfo) (string, error) {
	// 二采沿用首遍任务的 latent，必须调用同一任务的专用 endpoint。
	// 由 relay info 注入 origin task id，普通生成仍走 /v2/video_generation。
	if info.Action == constant.TaskActionSecondSampling && info.OriginTaskID != "" {
		return a.baseURL + "/v2/video_generation/" + url.PathEscape(info.OriginTaskID) + "/second-sampling", nil
	}
	return a.baseURL + "/v2/video_generation", nil
}

func (a *TaskAdaptor) BuildRequestHeader(_ *gin.Context, req *http.Request, _ *relaycommon.RelayInfo) error {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	return nil
}

func (a *TaskAdaptor) BuildRequestBody(c *gin.Context, info *relaycommon.RelayInfo) (io.Reader, error) {
	if info.Action == constant.TaskActionSecondSampling {
		value, exists := c.Get("second_sampling_request")
		if !exists {
			return nil, fmt.Errorf("second sampling parameters are missing")
		}
		request := struct {
			TargetResolution string  `json:"target_resolution"`
			DITSteps         int     `json:"dit_steps"`
			Scale            float64 `json:"scale"`
			Redraw           string  `json:"redraw"`
		}{}
		valueData, err := common.Marshal(value)
		if err != nil {
			return nil, err
		}
		if err := common.Unmarshal(valueData, &request); err != nil {
			return nil, err
		}
		data, err := common.Marshal(request)
		if err != nil {
			return nil, err
		}
		return bytes.NewReader(data), nil
	}
	req, err := relaycommon.GetTaskRequest(c)
	if err != nil {
		return nil, err
	}
	data, err := common.Marshal(buildVideoRequest(req, info.UpstreamModelName))
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(data), nil
}

func (a *TaskAdaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, requestBody io.Reader) (*http.Response, error) {
	return channel.DoTaskApiRequest(a, c, info, requestBody)
}

func (a *TaskAdaptor) DoResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (string, []byte, *taskdto.TaskError) {
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", nil, service.TaskErrorWrapper(err, "read_response_body_failed", http.StatusInternalServerError)
	}
	_ = resp.Body.Close()

	var createResponse CreateResponse
	if err := common.Unmarshal(responseBody, &createResponse); err != nil {
		return "", nil, service.TaskErrorWrapper(err, "unmarshal_response_body_failed", http.StatusInternalServerError)
	}
	if createResponse.TaskID == "" {
		return "", nil, service.TaskErrorWrapperLocal(fmt.Errorf("upstream task_id is empty"), "invalid_response", http.StatusBadGateway)
	}

	video := dto.NewVolcengineVideoTask()
	video.ID = info.PublicTaskID
	c.JSON(http.StatusOK, video)
	return createResponse.TaskID, responseBody, nil
}

func (a *TaskAdaptor) FetchTask(baseURL, key string, body map[string]any, proxy string) (*http.Response, error) {
	taskID, ok := body["task_id"].(string)
	if !ok || taskID == "" {
		return nil, fmt.Errorf("invalid task_id")
	}
	requestURL := normalizeBaseURL(baseURL) + "/v2/query/video_generation/" + url.PathEscape(taskID)
	req, err := http.NewRequest(http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	client, err := service.GetHttpClientWithProxy(proxy)
	if err != nil {
		return nil, fmt.Errorf("new proxy http client failed: %w", err)
	}
	return client.Do(req)
}

func (a *TaskAdaptor) CancelTask(baseURL, key string, taskID string, proxy string) (*http.Response, error) {
	if strings.TrimSpace(taskID) == "" {
		return nil, fmt.Errorf("invalid task_id")
	}

	req, err := http.NewRequest(
		http.MethodDelete,
		normalizeBaseURL(baseURL)+"/v2/video_generation/"+url.PathEscape(taskID),
		nil,
	)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	client, err := service.GetHttpClientWithProxy(proxy)
	if err != nil {
		return nil, fmt.Errorf("new proxy http client failed: %w", err)
	}
	return client.Do(req)
}

func (a *TaskAdaptor) ParseTaskResult(respBody []byte) (*relaycommon.TaskInfo, error) {
	var response QueryResponse
	if err := common.Unmarshal(respBody, &response); err != nil {
		return nil, fmt.Errorf("unmarshal task result failed: %w", err)
	}
	if response.Task.Status == "" {
		var errorResponse ErrorResponse
		if err := common.Unmarshal(respBody, &errorResponse); err == nil && errorResponse.Error.Message != "" {
			return nil, fmt.Errorf("minimax query failed (%s): %s", errorResponse.Error.HTTPCode, errorResponse.Error.Message)
		}
		return nil, fmt.Errorf("minimax query returned empty task status")
	}
	result := &relaycommon.TaskInfo{TaskID: response.Task.ID}
	switch response.Task.Status {
	case "queued":
		result.Status = model.TaskStatusQueued
		result.Progress = taskcommon.ProgressQueued
		if response.Task.Progress != nil && response.Task.Progress.Percent != nil && *response.Task.Progress.Percent >= 0 && *response.Task.Progress.Percent < 100 {
			result.Progress = fmt.Sprintf("%d%%", *response.Task.Progress.Percent)
		}
	case "processing", "running", "initializing", "sampling", "decoding":
		result.Status = model.TaskStatusInProgress
		result.Progress = taskcommon.ProgressInProgress
		if response.Task.Progress != nil && response.Task.Progress.Percent != nil && *response.Task.Progress.Percent >= 0 && *response.Task.Progress.Percent < 100 {
			result.Progress = fmt.Sprintf("%d%%", *response.Task.Progress.Percent)
		}
	case "succeeded":
		result.Status = model.TaskStatusSuccess
		result.Progress = taskcommon.ProgressComplete
		result.Url = response.Task.Content.URL
	case "failed", "cancelled", "expired":
		result.Status = model.TaskStatusFailure
		result.Progress = taskcommon.ProgressComplete
		result.Reason = response.Task.Status
		if response.Task.Error != nil {
			result.Code, _ = strconv.Atoi(response.Task.Error.Code)
			result.Reason = response.Task.Error.Message
		}
	}
	return result, nil
}

func (a *TaskAdaptor) GetModelList() []string {
	return []string{ModelName, GoldfishModelName}
}

func (a *TaskAdaptor) GetChannelName() string {
	return "minimax-video-v2"
}

func (a *TaskAdaptor) ConvertToOpenAIVideo(task *model.Task) ([]byte, error) {
	video := dto.NewVolcengineVideoTask()
	video.ID = task.TaskID
	video.SetStatus(string(task.Status))
	video.Progress = task.Progress
	var response QueryResponse
	if err := common.Unmarshal(task.Data, &response); err != nil {
		return nil, fmt.Errorf("unmarshal task data failed: %w", err)
	}
	if task.Status == model.TaskStatusSuccess {
		video.SetVideoURL(taskcommon.BuildProxyURL(task.TaskID))
	}
	if response.Task.Error != nil {
		video.Error = &dto.VolcengineVideoError{
			Code:    response.Task.Error.Code,
			Message: response.Task.Error.Message,
		}
	}
	return common.Marshal(video)
}

func (a *TaskAdaptor) EstimateBilling(c *gin.Context, info *relaycommon.RelayInfo) map[string]float64 {
	req, err := relaycommon.GetTaskRequest(c)
	if err != nil || info.PriceData.ModelPrice <= 0 {
		return nil
	}

	inputImages := 0
	hasReferenceVideo := false
	for _, item := range req.Content {
		if item.Type == "image_url" {
			inputImages++
		}
		if item.Type == "video_url" && item.Role == "reference_video" {
			hasReferenceVideo = true
		}
	}
	billableSeconds := req.DurationSeconds()
	if hasReferenceVideo {
		billableSeconds += maxReferenceInputSeconds
	}
	estimatedCost := info.PriceData.ModelPrice * float64(billableSeconds)
	if inputImages > freeInputImages {
		estimatedCost += extraImagePrice * float64(inputImages-freeInputImages)
	}
	return map[string]float64{"billable_units": estimatedCost / info.PriceData.ModelPrice}
}

func (a *TaskAdaptor) AdjustBillingOnCompleteChecked(task *model.Task, _ *relaycommon.TaskInfo) (int, *common.QuotaClamp) {
	if task == nil || task.PrivateData.BillingContext == nil {
		return 0, nil
	}
	var response QueryResponse
	if err := common.Unmarshal(task.Data, &response); err != nil {
		logger.LogWarn(context.Background(), fmt.Sprintf("MiniMax H3 task %s keeps its pre-consumed quota because completion usage could not be decoded: %v", task.TaskID, err))
		return 0, nil
	}
	if response.Task.Usage.TotalSeconds <= 0 {
		logger.LogWarn(context.Background(), fmt.Sprintf("MiniMax H3 task %s keeps its pre-consumed quota because completion usage is unavailable", task.TaskID))
		return 0, nil
	}

	billing := task.PrivateData.BillingContext
	if billing.ModelPrice <= 0 || billing.GroupRatio <= 0 {
		return 0, nil
	}
	cost := billing.ModelPrice * float64(response.Task.Usage.TotalSeconds)
	if response.Task.Usage.InputImageCount > freeInputImages {
		cost += extraImagePrice * float64(response.Task.Usage.InputImageCount-freeInputImages)
	}
	return common.QuotaFromFloatChecked(cost * common.QuotaPerUnit * billing.GroupRatio)
}

func (a *TaskAdaptor) UseCompletionBilling() {}

func normalizeBaseURL(baseURL string) string {
	baseURL = strings.TrimRight(baseURL, "/")
	if baseURL == "" || baseURL == legacyBaseURL {
		return defaultBaseURL
	}
	return baseURL
}
