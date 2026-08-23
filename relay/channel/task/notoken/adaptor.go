package notoken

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
	defaultBaseURL  = "https://notoken.pro"
	defaultDuration = 5
	taskPath        = "/api/v3/contents/generations/tasks"
)

var supportedModels = map[string]struct{}{
	"seedance-2.0-mini": {},
	"seedance-2.0-fast": {},
}

type contentItem struct {
	Type     string                     `json:"type"`
	Text     string                     `json:"text,omitempty"`
	ImageURL *relaycommon.VideoMediaURL `json:"image_url,omitempty"`
}

type createRequest struct {
	Model      string        `json:"model"`
	Content    []contentItem `json:"content"`
	Duration   int           `json:"duration"`
	Ratio      string        `json:"ratio,omitempty"`
	Resolution string        `json:"resolution,omitempty"`
	Seed       *int          `json:"seed,omitempty"`
	Watermark  *bool         `json:"watermark,omitempty"`
}

type responseTask struct {
	ID        string `json:"id"`
	Model     string `json:"model"`
	Status    string `json:"status"`
	Progress  int    `json:"progress"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
	Content   struct {
		VideoURL string `json:"video_url"`
	} `json:"content"`
	Error *struct {
		Message string `json:"message"`
		Code    string `json:"code"`
	} `json:"error"`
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
	if _, ok := supportedModels[info.UpstreamModelName]; !ok {
		return service.TaskErrorWrapperLocal(fmt.Errorf("NoToken does not support model %q", info.UpstreamModelName), "unsupported_model", http.StatusBadRequest)
	}
	if _, err := noTokenContent(req.VideoContent()); err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_content", http.StatusBadRequest)
	}
	info.Action = constant.TaskActionGenerate
	c.Set("task_request", req)
	return nil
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
	return a.baseURL + taskPath, nil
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
	content, err := noTokenContent(req.VideoContent())
	if err != nil {
		return nil, err
	}
	duration := req.DurationSeconds()
	if duration == 0 {
		duration = defaultDuration
	}
	body := createRequest{
		Model:      info.UpstreamModelName,
		Content:    content,
		Duration:   duration,
		Ratio:      req.AspectRatioValue(),
		Resolution: req.Resolution,
		Seed:       req.Seed,
		Watermark:  req.Watermark,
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
	if upstream.ID == "" {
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
	return upstream.ID, responseBody, nil
}

func (a *TaskAdaptor) FetchTask(baseURL, key string, body map[string]any, proxy string) (*http.Response, error) {
	taskID, ok := body["task_id"].(string)
	if !ok || taskID == "" {
		return nil, fmt.Errorf("invalid task_id")
	}
	requestURL := normalizeBaseURL(baseURL) + taskPath + "/" + url.PathEscape(taskID)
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
	result := &relaycommon.TaskInfo{TaskID: response.ID}
	switch response.Status {
	case "queued", "pending":
		result.Status = model.TaskStatusQueued
		result.Progress = taskcommon.ProgressQueued
	case "processing", "running", "in_progress":
		result.Status = model.TaskStatusInProgress
		result.Progress = fmt.Sprintf("%d%%", response.Progress)
		if response.Progress <= 0 || response.Progress >= 100 {
			result.Progress = taskcommon.ProgressInProgress
		}
	case "succeeded", "completed":
		result.Status = model.TaskStatusSuccess
		result.Progress = taskcommon.ProgressComplete
		result.Url = response.Content.VideoURL
	case "failed", "cancelled":
		result.Status = model.TaskStatusFailure
		result.Progress = taskcommon.ProgressComplete
		result.Reason = "video generation failed"
		if response.Error != nil && response.Error.Message != "" {
			result.Reason = response.Error.Message
		}
	default:
		return nil, fmt.Errorf("unknown NoToken task status %q", response.Status)
	}
	return result, nil
}

func (a *TaskAdaptor) ConvertToOpenAIVideo(task *model.Task) ([]byte, error) {
	video := task.ToOpenAIVideo()
	var response responseTask
	if err := common.Unmarshal(task.Data, &response); err != nil {
		return nil, fmt.Errorf("unmarshal NoToken task data failed: %w", err)
	}
	if video.Duration == 0 && task.PrivateData.VideoRequest != nil {
		video.Duration = task.PrivateData.VideoRequest.Duration
	}
	if video.Duration == 0 && task.PrivateData.BillingContext != nil {
		video.Duration = int(task.PrivateData.BillingContext.OtherRatios["seconds"])
	}
	if video.Duration > 0 {
		video.Seconds = strconv.Itoa(video.Duration)
	}
	if task.PrivateData.VideoRequest != nil {
		video.AspectRatio = task.PrivateData.VideoRequest.AspectRatio
		video.Resolution = task.PrivateData.VideoRequest.Resolution
	}
	if task.Status == model.TaskStatusSuccess && response.Content.VideoURL != "" {
		video.VideoURL = response.Content.VideoURL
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

func noTokenContent(content []relaycommon.VideoContentItem) ([]contentItem, error) {
	items := make([]contentItem, 0, len(content))
	for _, item := range content {
		switch item.Type {
		case "text":
			if strings.TrimSpace(item.Text) == "" {
				return nil, fmt.Errorf("text content must not be empty")
			}
			items = append(items, contentItem{Type: item.Type, Text: item.Text})
		case "image_url":
			if item.ImageURL == nil || strings.TrimSpace(item.ImageURL.URL) == "" {
				return nil, fmt.Errorf("image_url is required")
			}
			items = append(items, contentItem{Type: item.Type, ImageURL: &relaycommon.VideoMediaURL{URL: item.ImageURL.URL}})
		default:
			return nil, fmt.Errorf("NoToken does not support content type %q", item.Type)
		}
	}
	return items, nil
}

func normalizeBaseURL(baseURL string) string {
	baseURL = strings.TrimRight(baseURL, "/")
	if baseURL == "" {
		return defaultBaseURL
	}
	return baseURL
}
