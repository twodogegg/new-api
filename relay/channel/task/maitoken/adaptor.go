package maitoken

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	taskdto "github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay/channel"
	taskcommon "github.com/QuantumNous/new-api/relay/channel/task/taskcommon"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

const (
	defaultBaseURL  = "https://api.mai-token.com"
	defaultDuration = 4
	minDuration     = 4
	maxDuration     = 15
	maxImages       = 9
	maxVideos       = 3
	maxAudios       = 3
)

var modelResolutions = map[string]string{
	"sd-2.0-1080p": "1080p",
	"sd-2.0-720p":  "720p",
	"sd-2.0-480p":  "480p",
	"sd-fast-720p": "720p",
	"sd-fast-480p": "480p",
	"sd-mini-720p": "720p",
	"sd-mini-480p": "480p",
}

var supportedRatios = map[string]bool{
	"16:9": true,
	"9:16": true,
	"1:1":  true,
	"4:3":  true,
	"3:4":  true,
	"21:9": true,
}

type createRequest struct {
	Model         string                         `json:"model"`
	Prompt        string                         `json:"prompt"`
	Content       []relaycommon.VideoContentItem `json:"content"`
	Seconds       string                         `json:"seconds,omitempty"`
	Ratio         string                         `json:"ratio,omitempty"`
	Size          string                         `json:"size,omitempty"`
	Resolution    string                         `json:"resolution,omitempty"`
	GenerateAudio *bool                          `json:"generate_audio,omitempty"`
	Seed          *int                           `json:"seed,omitempty"`
}

type responseTask struct {
	ID          string `json:"id"`
	TaskID      string `json:"task_id,omitempty"`
	Object      string `json:"object"`
	Model       string `json:"model"`
	Status      string `json:"status"`
	Progress    int    `json:"progress"`
	CreatedAt   int64  `json:"created_at"`
	CompletedAt int64  `json:"completed_at,omitempty"`
	Seconds     any    `json:"seconds,omitempty"`
	Ratio       string `json:"ratio,omitempty"`
	Size        string `json:"size,omitempty"`
	Resolution  string `json:"resolution,omitempty"`
	VideoURL    string `json:"video_url,omitempty"`
	Error       *struct {
		Message string `json:"message"`
		Code    string `json:"code"`
	} `json:"error,omitempty"`
}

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
	if taskErr := relaycommon.ValidateMultipartDirect(c, info); taskErr != nil {
		return taskErr
	}
	req, err := relaycommon.GetTaskRequest(c)
	if err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	if code, err := validateRequest(&req, info.UpstreamModelName); err != nil {
		return service.TaskErrorWrapperLocal(err, code, http.StatusBadRequest)
	}
	info.Action = constant.TaskActionGenerate
	c.Set("task_request", req)
	return nil
}

func validateRequest(req *relaycommon.TaskSubmitReq, modelName string) (string, error) {
	expectedResolution, ok := modelResolutions[modelName]
	if !ok {
		return "unsupported_model", fmt.Errorf("MAI Token does not support model %q", modelName)
	}

	if req.HasDuration() && req.Duration <= 0 {
		return "invalid_duration", fmt.Errorf("duration must be a positive integer")
	}
	if req.HasSeconds() {
		if strings.TrimSpace(req.Seconds) == "" {
			return "invalid_duration", fmt.Errorf("seconds must be a positive integer")
		}
		if _, err := strconv.Atoi(req.Seconds); err != nil {
			return "invalid_duration", fmt.Errorf("seconds must be an integer")
		}
		seconds, _ := strconv.Atoi(req.Seconds)
		if seconds <= 0 {
			return "invalid_duration", fmt.Errorf("seconds must be a positive integer")
		}
	}
	duration := req.DurationSeconds()
	if duration == 0 {
		duration = defaultDuration
	}
	maxAllowedDuration := min(maxDuration, relaycommon.MaxTaskDurationSeconds)
	if duration < minDuration || duration > maxAllowedDuration {
		return "invalid_duration", fmt.Errorf("duration must be between %d and %d", minDuration, maxAllowedDuration)
	}
	if req.Resolution != "" && req.Resolution != expectedResolution {
		return "invalid_resolution", fmt.Errorf("resolution must be %s for model %s", expectedResolution, modelName)
	}
	if ratio := req.AspectRatioValue(); ratio != "" && !supportedRatios[ratio] {
		return "invalid_aspect_ratio", fmt.Errorf("unsupported aspect_ratio %q", ratio)
	}
	if req.Watermark != nil {
		return "unsupported_parameter", fmt.Errorf("MAI Token does not support watermark")
	}

	images := 0
	videos := 0
	audios := 0
	firstFrames := 0
	lastFrames := 0
	for _, item := range req.VideoContent() {
		switch item.Type {
		case "text":
			if strings.TrimSpace(item.Text) == "" {
				return "invalid_content", fmt.Errorf("text content must not be empty")
			}
		case "image_url":
			if item.ImageURL == nil || strings.TrimSpace(item.ImageURL.URL) == "" {
				return "invalid_content", fmt.Errorf("image_url is required")
			}
			images++
			switch item.Role {
			case "", "reference_image":
			case "first_frame":
				firstFrames++
			case "last_frame":
				lastFrames++
			default:
				return "invalid_content", fmt.Errorf("unsupported image role %q", item.Role)
			}
		case "video_url":
			if item.VideoURL == nil || strings.TrimSpace(item.VideoURL.URL) == "" || (item.Role != "" && item.Role != "reference_video") {
				return "invalid_content", fmt.Errorf("invalid reference video")
			}
			videos++
		case "audio_url":
			if item.AudioURL == nil || strings.TrimSpace(item.AudioURL.URL) == "" || (item.Role != "" && item.Role != "reference_audio") {
				return "invalid_content", fmt.Errorf("invalid reference audio")
			}
			audios++
		default:
			return "invalid_content", fmt.Errorf("unsupported content type %q", item.Type)
		}
	}
	if images > maxImages || videos > maxVideos || audios > maxAudios {
		return "invalid_content", fmt.Errorf("reference media exceeds MAI Token limits")
	}
	if firstFrames > 1 || lastFrames > 1 || (lastFrames > 0 && firstFrames == 0) {
		return "invalid_content", fmt.Errorf("invalid first or last frame inputs")
	}
	if (videos > 0 || audios > 0) && images == 0 {
		return "invalid_content", fmt.Errorf("video or audio references require at least one image")
	}
	return "", nil
}

func (a *TaskAdaptor) EstimateBilling(c *gin.Context, _ *relaycommon.RelayInfo) map[string]float64 {
	req, err := relaycommon.GetTaskRequest(c)
	if err != nil {
		return nil
	}
	duration := req.DurationSeconds()
	if duration == 0 {
		duration = defaultDuration
	}
	return map[string]float64{"seconds": float64(duration)}
}

func (a *TaskAdaptor) BuildRequestURL(_ *relaycommon.RelayInfo) (string, error) {
	return a.baseURL + "/v1/videos", nil
}

func (a *TaskAdaptor) BuildRequestHeader(_ *gin.Context, req *http.Request, _ *relaycommon.RelayInfo) error {
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	return nil
}

func (a *TaskAdaptor) BuildRequestBody(c *gin.Context, info *relaycommon.RelayInfo) (io.Reader, error) {
	req, err := relaycommon.GetTaskRequest(c)
	if err != nil {
		return nil, err
	}
	duration := req.DurationSeconds()
	if duration == 0 {
		duration = defaultDuration
	}
	content := req.VideoContent()
	for i := range content {
		switch content[i].Type {
		case "image_url":
			if content[i].Role == "" {
				content[i].Role = "reference_image"
			}
		case "video_url":
			if content[i].Role == "" {
				content[i].Role = "reference_video"
			}
		case "audio_url":
			if content[i].Role == "" {
				content[i].Role = "reference_audio"
			}
		}
	}
	body := createRequest{
		Model:         info.UpstreamModelName,
		Prompt:        req.Prompt,
		Content:       content,
		Seconds:       strconv.Itoa(duration),
		Ratio:         req.AspectRatioValue(),
		Size:          req.Size,
		Resolution:    req.Resolution,
		GenerateAudio: req.GenerateAudio,
		Seed:          req.Seed,
	}
	data, err := common.Marshal(body)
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

	var upstream responseTask
	if err := common.Unmarshal(responseBody, &upstream); err != nil {
		return "", nil, service.TaskErrorWrapper(err, "unmarshal_response_body_failed", http.StatusInternalServerError)
	}
	upstreamID := upstream.ID
	if upstreamID == "" {
		upstreamID = upstream.TaskID
	}
	if upstreamID == "" {
		return "", nil, service.TaskErrorWrapperLocal(fmt.Errorf("upstream task id is empty"), "invalid_response", http.StatusBadGateway)
	}

	video := dto.NewOpenAIVideo()
	video.ID = info.PublicTaskID
	video.TaskID = info.PublicTaskID
	video.Model = info.OriginModelName
	video.CreatedAt = time.Now().Unix()
	if req, err := relaycommon.GetTaskRequest(c); err == nil {
		video.Duration = req.DurationSeconds()
		if video.Duration == 0 {
			video.Duration = defaultDuration
		}
		video.Seconds = strconv.Itoa(video.Duration)
		video.AspectRatio = req.AspectRatioValue()
		video.Resolution = req.Resolution
	}
	c.JSON(http.StatusOK, video)
	return upstreamID, responseBody, nil
}

func (a *TaskAdaptor) FetchTask(baseURL, key string, body map[string]any, proxy string) (*http.Response, error) {
	taskID, ok := body["task_id"].(string)
	if !ok || taskID == "" {
		return nil, fmt.Errorf("invalid task_id")
	}
	requestURL := normalizeBaseURL(baseURL) + "/v1/videos/" + url.PathEscape(taskID)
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

func (a *TaskAdaptor) ParseTaskResult(respBody []byte) (*relaycommon.TaskInfo, error) {
	var response responseTask
	if err := common.Unmarshal(respBody, &response); err != nil {
		return nil, fmt.Errorf("unmarshal task result failed: %w", err)
	}
	taskID := response.ID
	if taskID == "" {
		taskID = response.TaskID
	}
	result := &relaycommon.TaskInfo{TaskID: taskID}
	switch response.Status {
	case "queued", "pending":
		result.Status = model.TaskStatusQueued
		result.Progress = taskcommon.ProgressQueued
	case "in_progress", "processing", "running":
		result.Status = model.TaskStatusInProgress
		result.Progress = fmt.Sprintf("%d%%", response.Progress)
		if response.Progress <= 0 || response.Progress >= 100 {
			result.Progress = taskcommon.ProgressInProgress
		}
	case "completed", "succeeded":
		result.Status = model.TaskStatusSuccess
		result.Progress = taskcommon.ProgressComplete
	case "failed", "cancelled":
		result.Status = model.TaskStatusFailure
		result.Progress = taskcommon.ProgressComplete
		result.Reason = "video generation failed"
		if response.Error != nil {
			result.Reason = response.Error.Message
		}
	default:
		return nil, fmt.Errorf("unknown MAI Token task status %q", response.Status)
	}
	return result, nil
}

func (a *TaskAdaptor) ConvertToOpenAIVideo(task *model.Task) ([]byte, error) {
	video := task.ToOpenAIVideo()
	var response responseTask
	if err := common.Unmarshal(task.Data, &response); err != nil {
		return nil, fmt.Errorf("unmarshal task data failed: %w", err)
	}
	video.Duration = responseDuration(response.Seconds)
	if video.Duration == 0 && task.PrivateData.VideoRequest != nil {
		video.Duration = task.PrivateData.VideoRequest.Duration
	}
	if video.Duration == 0 && task.PrivateData.BillingContext != nil {
		video.Duration = int(task.PrivateData.BillingContext.OtherRatios["seconds"])
	}
	if video.Duration > 0 {
		video.Seconds = strconv.Itoa(video.Duration)
	}
	video.AspectRatio = response.Ratio
	video.Size = response.Size
	video.Resolution = response.Resolution
	if task.PrivateData.VideoRequest != nil {
		if video.AspectRatio == "" {
			video.AspectRatio = task.PrivateData.VideoRequest.AspectRatio
		}
		if video.Size == "" {
			video.Size = task.PrivateData.VideoRequest.Size
		}
		if video.Resolution == "" {
			video.Resolution = task.PrivateData.VideoRequest.Resolution
		}
	}
	if video.Resolution == "" {
		modelName := response.Model
		if modelName == "" {
			modelName = task.Properties.UpstreamModelName
		}
		video.Resolution = modelResolutions[modelName]
	}
	if task.Status == model.TaskStatusSuccess {
		video.VideoURL = taskcommon.BuildProxyURL(task.TaskID)
		video.SetMetadata("url", video.VideoURL)
	}
	if response.Error != nil {
		video.Error = &dto.OpenAIVideoError{Code: response.Error.Code, Message: response.Error.Message}
	}
	return common.Marshal(video)
}

func (a *TaskAdaptor) GetModelList() []string {
	return ModelList
}

func (a *TaskAdaptor) GetChannelName() string {
	return ChannelName
}

func responseDuration(value any) int {
	switch seconds := value.(type) {
	case string:
		result, _ := strconv.Atoi(seconds)
		if result < 0 || result > maxDuration {
			return 0
		}
		return result
	case float64:
		if seconds < 0 || seconds > maxDuration {
			return 0
		}
		return int(seconds)
	case int:
		if seconds < 0 || seconds > maxDuration {
			return 0
		}
		return seconds
	default:
		return 0
	}
}

func normalizeBaseURL(baseURL string) string {
	baseURL = strings.TrimRight(baseURL, "/")
	if baseURL == "" {
		return defaultBaseURL
	}
	return baseURL
}
